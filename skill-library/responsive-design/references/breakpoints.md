# 响应式断点与布局参考

## 1. 移动优先

先写移动端样式，再用 `min-width` 逐级增强：

```css
/* 基础：手机 */
.container { padding: 0 16px; }

@media (min-width: 768px) {
  .container { padding: 0 24px; }
}

@media (min-width: 1024px) {
  .container { max-width: 1120px; margin: 0 auto; }
}
```

## 2. 建议断点

| 断点 | 目标设备 | 典型布局 |
|---|---|---|
| 默认 | 手机（<768px） | 单列 |
| `min-width: 768px` | 平板 | 两列 |
| `min-width: 1024px` | 桌面 | 三列或侧边栏 |
| `min-width: 1280px` | 大屏 | 限制最大宽度 |

不要为每个组件单独造断点，优先复用这四档。

## 3. 容器与网格

```css
.container {
  width: 100%;
  max-width: 1120px;
  margin-inline: auto;
  padding-inline: 16px;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 24px;
}
```

- 用 `auto-fit + minmax` 让卡片自动换列；
- 避免给容器写死 `width: 1200px`；
- 间距用 `gap`，不要用 margin 拼。

## 4. 字体与触控

- 标题可以使用 `clamp()` 平滑缩放：

```css
h1 { font-size: clamp(28px, 5vw, 48px); }
```

- 正文不小于 16px；
- 可点击区域至少 44×44px；
- 移动端导航优先折叠为菜单按钮。

## 5. 图片与媒体

```css
img, video {
  max-width: 100%;
  height: auto;
  display: block;
}
```

- 避免固定的 `width` 和 `height` 同时写死；
- 需要裁切时用 `object-fit: cover`。

## 6. 交付前检查

- [ ] 320px 宽度下没有横向滚动
- [ ] 768px 下导航不换行错位
- [ ] 1024px 下内容没有过窄或过宽
- [ ] 图片不会撑破容器
- [ ] 长英文单词或 URL 能正常换行
- [ ] 触控目标不重叠
