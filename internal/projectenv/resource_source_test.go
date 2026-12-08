package projectenv

import "testing"

func TestPoolIdentityDeduplicatesEqualAdapterFieldValuesAcrossSources(t *testing.T) {
	first := ResourceSource{Kind: ResourceSourceNative, ID: "repo-one", Label: "Repo one"}
	second := ResourceSource{Kind: ResourceSourceNative, ID: "repo-two", Label: "Repo two"}

	firstIdentity := poolItemIdentity(PoolItem{Adapter: AdapterGit, Field: "user.email", Value: "dev@example.com", Source: first})
	secondIdentity := poolItemIdentity(PoolItem{Adapter: AdapterGit, Field: "user.email", Value: "dev@example.com", Source: second})
	if firstIdentity != secondIdentity {
		t.Fatalf("equal adapter field values have different identities: %q != %q", firstIdentity, secondIdentity)
	}
	if firstIdentity == poolItemIdentity(PoolItem{Adapter: AdapterGit, Field: "user.name", Value: "dev@example.com", Source: first}) {
		t.Fatal("different fields must retain different identities")
	}
}
