package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// File transfers never buffer an entire Docker archive. Closing the pipe and cancelling the
// command context releases both the producer and the child process on every early return.
func (c *Client) fileStream(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, fallbackTimeout)
		defer cancel()
	}
	if c.stream != nil {
		return c.stream(ctx, args, in, out)
	}
	cmd := exec.CommandContext(ctx, c.Command(), args...)
	cmd.Stdin, cmd.Stdout = in, out
	var stderr cappedStderr
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return errors.New(detail)
		}
		return fmt.Errorf("docker file transfer: %w", err)
	}
	return nil
}

type cappedStderr struct{ bytes.Buffer }

func (b *cappedStderr) Write(p []byte) (int, error) {
	n := len(p)
	if left := 64*1024 - b.Len(); left > 0 {
		if len(p) > left {
			p = p[:left]
		}
		_, _ = b.Buffer.Write(p)
	}
	return n, nil
}

func (c *Client) consumeFile(ctx context.Context, id, filePath string, consume func(*tar.Header, io.Reader) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	done := make(chan error, 1)
	go func() {
		err := c.fileStream(ctx, []string{"cp", id + ":" + filePath, "-"}, nil, w)
		_ = w.CloseWithError(err)
		done <- err
	}()
	tr := tar.NewReader(r)
	h, err := tr.Next()
	if err == nil {
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA {
			err = errors.New("only a regular file can be read or downloaded")
		} else {
			err = consume(h, tr)
		}
	}
	if err == nil {
		if _, nextErr := tr.Next(); nextErr != io.EOF {
			if nextErr == nil {
				err = errors.New("unexpected extra file in Docker archive")
			} else {
				err = nextErr
			}
		}
	}
	if err != nil {
		cancel()
		_ = r.CloseWithError(err)
		streamErr := <-done
		if streamErr != nil && (err == io.EOF || errors.Is(err, context.Canceled)) {
			return streamErr
		}
		return err
	}
	// Docker may append tar padding after the end marker. Drain it so the subprocess can exit.
	_, drainErr := io.Copy(io.Discard, r)
	streamErr := <-done
	if streamErr != nil {
		return streamErr
	}
	return drainErr
}

func (c *Client) sendFile(ctx context.Context, id, dir string, h *tar.Header, source io.Reader) error {
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		tw := tar.NewWriter(w)
		err := tw.WriteHeader(h)
		if err == nil {
			_, err = io.CopyN(tw, source, h.Size)
		}
		if closeErr := tw.Close(); err == nil {
			err = closeErr
		}
		_ = w.CloseWithError(err)
		done <- err
	}()
	err := c.fileStream(ctx, []string{"cp", "-a", "-", id + ":" + dir}, r, io.Discard)
	_ = r.CloseWithError(err)
	producerErr := <-done
	if err != nil {
		return err
	}
	return producerErr
}
