# Rootyard 图标视觉相似性检查与调整

检查日期：2026-12-02。

以下检查针对 [第一版 R 字母图标](./rootyard-icon-v1.svg)。当前应用图标已在
2026-12-03 调整为第三版「项目 + 运行」；前两版的对照图与来源作为历史记录保留。

## 第一版结论

在本次核对的 10 个产品、11 个图标中，没有看到与第一版 Rootyard 完全一致的图标。
其中 Rivet.dev 的「几何 R + 分离的右下斜腿」与 Rootyard 的构图较接近；
Revolut 的断开式 R 也有相似处。深绿底、浅色主体和绿色斜腿提供了配色差异，
但不足以单独建立独特的主体轮廓。建议继续调整主体造型后再定稿。

这是人工视觉判断，没有计算或声称相似度百分比。

![原色图标对照](./rootyard-icon-similarity.png)

## 主要对照

| 产品 | 相似处 | 可区分处 | 来源 |
| --- | --- | --- | --- |
| Rivet.dev | 几何 R、分离的斜腿、深色圆角容器，是本次候选中构图较接近的一项 | 双层边框、分开的竖干与上半圆、灰白单色；Rootyard 的竖干与字碗连为一体 | [官网](https://rivet.dev/) |
| Revolut（含 Teens） | 字母竖干与弧形上部采用断开处理，保留明显的右下斜腿 | 断开位置不同、黑白或荧光黄配色；Rootyard 把右下斜腿单独着色 | [App Store](https://apps.apple.com/us/app/revolut-send-spend-and-save/id932493382)、[Teens](https://apps.apple.com/us/app/revolut-teen-finance/id1499857038) |
| Resend | 以几何 R 为核心，上部弧形与右下斜腿占主导 | 主体缺少独立竖干、转折形状不同，黑白配色 | [官网](https://resend.com/) |
| Readwise Reader | 深色底上的浅色大写 R | 衬线、折页效果、蓝色装饰和内部三角留白 | [App Store](https://apps.apple.com/us/app/readwise-reader/id1567599761) |
| Rize | 深色圆角底上的浅色 R | 细线轮廓字体，没有独立着色的斜腿；对照使用官网 48 px favicon | [官网](https://rize.io/) |
| Radmin | 方形容器与字母/方向图形 | 多层蓝色窗口和箭头，主体轮廓差异明显 | [官网](https://www.radmin.com/) |
| Rivet / Ironclad | 几何字母 R 和方形框架 | 橙色边框、斜向切分、主体连接关系不同 | [官网](https://rivet.ironcladapp.com/) |
| Reclaim.ai | 几何图形的组合 | 当前官网图标是四个蓝黑几何块，与 R 轮廓不同 | [官网](https://reclaim.ai/) |
| Routinery | 应用图标中的简洁几何图形 | 当前商店图标是圆环与箭头，不是 R | [App Store](https://apps.apple.com/us/app/routine-planner-habit-tracker/id1450486923) |
| Rive | 以几何 R 和右下斜腿为核心 | 横向展开、没有完整竖干，黑白配色 | [官网](https://rive.app/) |

## 方法与范围

- 从候选产品官网的 favicon / apple-touch-icon 元数据，以及 Apple 应用商店公开接口下载当前图标。
- 对照图保留原色、原轮廓，仅统一显示尺寸；透明部分显示在对照底色上。
- 原始图标地址记录在 [来源清单](./icon-similarity-sources.json)。第三方标志仅用于本次视觉对照。
- 浏览器读取受到权限限制；关键词搜索还遇到 JavaScript、验证码或无关结果，未将这些搜索结果当作“没有重复”的证据。
- 本次是有限候选的定向核对，未完成全网反向图片搜索和商标数据库检索，不能据此保证图标唯一或得出商标可注册结论。

## 第二版调整：2026-12-03

第二版用「庭院围合 + 入口路径」替换 R 字母：浅色框围出中央工作区，绿色折线
从中央延伸至右下角。主体采用直角路径，外角略带圆角，保留深森林绿底色。
128 单位的路径宽度和 48 单位的分隔用于兼顾 16–32 px 图标的辨识度。

![第一版、第二版与上一轮候选的轮廓对照](./rootyard-icon-revision.png)

与上一轮的 Rivet.dev、Revolut 相比，第二版不再具有 R 的字碗和右下斜腿，
主要轮廓已变为方形围合与直角入口。这里使用上一轮下载的官方图标进行人工对照，
没有执行新一轮全网相似性检索，不能据此推导第二版的唯一性。

第二版的 [SVG 快照](./rootyard-icon-v2.svg) 和
[尺寸与背景预览](./rootyard-icon-v2-preview.png) 保留，供后续比较。

## 第三版调整：2026-12-03

第三版围绕「本地项目 + 启动运行」设计。带凸起标签的浅色文件夹表示项目目录；
绿色运行箭头占据文件夹右下角的开口，表达从项目目录启动命令。
外框宽度为 96 单位，保留充足留白，避免缩小后将文件夹和箭头混成一块。

![三版设计方向对照](./rootyard-icon-directions.png)

这次调整回应第二版产品关联性偏弱的问题。深绿底、浅色项目轮廓和绿色运行符号
共同构成当前版本；相似性检查的范围仍以上述记录为准，本节不增加唯一性结论。

当前 [SVG 源文件](../../build/appicon.svg)、PNG、Windows ICO 和网站 favicon 已同步。
[尺寸与背景预览](./rootyard-icon-preview.png) 展示第三版在浅色、深色背景及 16–128 px 下的效果。
