# HTML 生成检查清单

生成完 HTML 后，按下面的顺序逐项检查。

## 1. 文档基础

- [ ] 第一行是 `<!DOCTYPE html>`
- [ ] `<html>` 设置了 `lang="zh-CN"`（或对应语言）
- [ ] `<head>` 包含 `<meta charset="UTF-8">`
- [ ] 包含 `<meta name="viewport" content="width=device-width, initial-scale=1.0">`
- [ ] 有 `<title>`，能说明页面内容
- [ ] CSS 通过 `<link rel="stylesheet">` 引入，JS 用 `defer`

## 2. 语义结构

- [ ] 页面只有一个 `<main>`
- [ ] 导航使用 `<nav>`，并带 `aria-label`
- [ ] 头部、内容区、页脚分别使用 `header` / `main` / `footer`
- [ ] 独立内容块使用 `<section>` 或 `<article>`
- [ ] 标题按 `h1 → h2 → h3` 顺序，不跳级
- [ ] 每页只有一个 `h1`

## 3. 可访问性

- [ ] 所有 `<img>` 都有 `alt`；纯装饰图片用 `alt=""`
- [ ] 表单控件都有对应的 `<label>`
- [ ] 按钮用 `<button>`，跳转用 `<a href>`
- [ ] 可点击区域至少 44×44px
- [ ] 图标按钮带 `aria-label`
- [ ] 键盘可以访问所有交互元素

## 4. 链接与资源

- [ ] 没有空的 `href="#"`，除非明确是占位
- [ ] 外链使用 `rel="noopener noreferrer"`（`target="_blank"` 时）
- [ ] CSS/JS 路径与生成的文件名一致
- [ ] 没有引用不存在的图片或字体

## 5. 代码质量

- [ ] 没有无意义的嵌套 `<div>`
- [ ] 缩进统一，标签正确闭合
- [ ] 没有重复的 `id`
- [ ] 内联样式只用于必须动态计算的场景

## 6. 交付前

- [ ] 在浏览器中打开，控制台没有报错
- [ ] 移动端宽度下没有横向滚动
- [ ] 页面主要内容不依赖 JS 也能阅读
