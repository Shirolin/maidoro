Maidoro 默认主题：Pink Maid（章鱼女仆）v0.3.5
角色为希落凛二次元形象的女仆变体：粉发、中分刘海、两侧带吸盘环的触手卷、藏青女仆裙+白色围裙（粉色章鱼徽记）、白色褶边头饰。注意：不是角色的原服装（卫衣/毛衣那套，见 pink-casual 主题）。

assets/ 10 个状态（idle/focus/focus-end/break/long-break/paused/celebrate/drag/poke/mini）：
- 主力：同名透明 WebM 逐帧动画（VP9 Alpha，640x640、mini 256x256，24fps，无音轨），含眨眼/呼吸/发丝与触手卷飘动等局部动画；除 poke 为单次反应外均为首尾同基准帧无缝循环。双脚锚点对齐画布 (50%, 92%)。
- static 回退：同名 640x640 透明 PNG 静帧（mini 256x256），低功耗/减弱动态/首帧占位用。
- 旧程序化 WebP 动图（idle/focus/focus-end/break/long-break/celebrate/mini）保留作兼容回退，不再是主力。
theme.json v0.3.5：states.<state>.image 指向 .webm、static 指向 .png、motionMode=native（前端不要再叠加整图浮动/呼吸，避免双重晃动；仅叠拖拽钟摆、戳波纹、庆祝粒子与状态间交叉叠化），poke 带 loop=false。vfxEnabled 与 floatAmp 等字段保留兼容。
dialogues.json 为台词组；icons/ 为应用与托盘图标（maidoro.ico + 托盘四态）。
celebrate 已重做为转一圈+双手比耶眨眼（三段式切 enter/loop/exit，loop 为 ping-pong 无缝循环），本体与 idle 天然对齐、无缩放补丁，前端不要做缩放补偿。女仆版另含 focus/break/celebrate/focus-end/long-break 的 enter/exit 过渡 WebM（theme.json states.<state>.transitions 登记）。
celebrate 过渡时长：enter 2042ms / exit 1042ms（theme.json 已登记，前端勿假设 ≤1s）。
