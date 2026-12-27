Maidoro 主题：Pink Casual（日常装）v0.4.8
角色为希落凛二次元形象原服装：粉发、中分刘海、两侧带吸盘环的触手卷、藏青连帽开衫（粉内衬、左胸章鱼徽章、粉边斜口袋、抽绳、衣摆青色拉链环）、米色针织衫+粉白条纹打底、白裙、黑过膝袜、棕乐福鞋。与章鱼女仆主题（pink-maid，默认）同规格、可切换。

assets/ 10 个状态（idle/focus/focus-end/break/long-break/paused/celebrate/drag/poke/mini）：
- 主力：同名透明 WebM 逐帧动画（VP9 Alpha，640x640、mini 256x256，24fps，无音轨），含眨眼/呼吸/发丝与触手卷飘动等局部动画；除 poke 为单次反应外均为首尾同基准帧无缝循环。双脚锚点对齐画布 (50%, 92%)。
- static 回退：同名 640x640 透明 PNG 静帧（mini 256x256），低功耗/减弱动态/首帧占位用。
- 旧程序化 WebP 动图（idle/focus/focus-end/break/long-break/celebrate/mini）保留作兼容回退，不再是主力。
theme.json v0.4.8：states.<state>.image 指向 .webm、static 指向 .png、motionMode=native（前端不要再叠加整图浮动/呼吸，避免双重晃动；仅叠拖拽钟摆、戳波纹、庆祝粒子与状态间交叉叠化），poke 带 loop=false。vfxEnabled 与 floatAmp 等字段保留兼容。
dialogues.json 为日常装台词组；icons/ 为应用与托盘图标。
celebrate 已在素材侧按头部/本体尺寸等比放大 ×1.14 与 idle 对齐（锚点不变），前端不要再做缩放补偿。已同步 focus/focus-end/break/long-break/celebrate/drag/paused 的 enter/exit 过渡 WebM（theme.json states.<state>.transitions 登记）。
