(() => {
  "use strict";

  const I18N = {
    "zh-CN": {
      pageTitle: "Maidoro — 治愈系桌面陪伴番茄钟",
      pageDescription:
        "Maidoro 是一款跨平台温柔陪伴型二次元章鱼小女仆桌宠番茄钟（Windows / macOS / Linux），透明悬浮不挡视线、VP9 透明通道过渡动画、白噪音混音器与 100% 本地开源运行。",
      ogTitle: "Maidoro — 治愈系桌面陪伴番茄钟",
      ogDescription: "无边框透明住进电脑一角，章鱼小女仆陪你把每一段专注都过成温暖日常。跨平台开源桌宠番茄钟，100% 本地运行。",
      nav: {
        hero: "桌角陪伴",
        physics: "桌宠物理",
        wardrobe: "换装衣橱",
        night: "雨夜小窝",
        bond: "羁绊图鉴",
        shots: "实机截图",
        download: "免费下载",
        pauseMotion: "暂停动效",
        resumeMotion: "恢复动效",
      },
      a11y: {
        mainNav: "主导航",
        langToggle: "切换语言：中文 / EN",
        pokeDemo: "戳一戳 Maidoro 的脸颊",
        outfitSelector: "服装选择",
        ambientPresets: "环境声景预设",
        nookProgress: "今日小番茄专注进度",
        bondProgress: "羁绊好感度进度",
        sakuraHeatmap: "近 90 天专注热力图",
        lightboxClose: "关闭截图预览",
        lightboxPrev: "上一张截图",
        lightboxNext: "下一张截图",
      },
      act1: {
        badge: "桌角治愈陪伴",
        titleTop: "叮咚！你的专属",
        titleHighlight: "章鱼小女仆已上线",
        subtitle: "无边框透明住进电脑一角，陪你把每一段专注都过成温暖日常。",
        pill1: "透明悬浮不挡视线",
        pill2: "轻点开启 25 分钟陪伴",
        ritualTitle: "今日桌角治愈节奏",
        ritualBadge: "透明无边框 · 零打扰",
        stat1: "一轮番茄专注",
        stat2: "奉茶远眺休息",
        stat3: "本地离线守护",
        deskWindowTitle: "我的午后灵感手账.md",
        deskHeading: "今日小目标与灵感速写",
        deskLine1: "把草莓牛奶配色整理进角色设定集",
        deskLine2: "下午泡一杯热红茶，专注完成两轮线稿",
        deskLine3: "休息时记得跟着小女仆做一次远眺放松~",
        deskTodoDone: "整理色彩参考卡",
        deskTodoActive: "绘制小章鱼贴纸表情包",
        memoTitle: "午后小便签",
        memoBody: "画完这轮线稿去泡杯草莓红茶，记得眺望远方 ♪",
        doodleLabel: "小章鱼草稿 #04",
        bubble: "主人，这一轮专注我陪你一起~",
        bubblePaused: "先喘口气休息一下吧，准备好了再点我继续~",
        pokeHint: "戳我试试 ✦",
        phaseBadge: "专注",
        phasePaused: "暂停",
        tagBadge: "#画画创作",
      },
      act2: {
        badge: "鲜活桌宠物理",
        titleTop: "戳一戳会害羞，",
        titleHighlight: "拎起来晕乎乎~",
        card1Tag: "连戳脸颊 · 爱心暴击",
        card1Bubble: "呀，会痒的啦~ 我在认真帮你看时间呢！",
        card2Tag: "拖拽悬浮 · 自由摆位",
        card2Heading: "随手拎去屏幕任意角落",
        card2Sub: "蚊香眼扑腾 · 松手 Q 弹落地站稳",
        dragDropAction: "松手看 Q 弹落地 ↓",
        dragLiftAction: "按住拎起来看看 ↑",
        card3Tag: "变身迷你眨眼徽章",
        card3Sub: "一键点击穿透 · 安静陪读零打扰",
        card3GhostChip: "点击穿透开启中",
        card3SolidChip: "实体交互模式",
        ghostPercent: "65% 半透明",
        solidPercent: "100% 实体",
        ghostToggleOff: "切换实体态预览",
        ghostToggleOn: "开启穿透幽灵态",
        editorTitle: "灵感手账.md",
        editorLine1: "# 角色配色设定 v2",
        editorLine2: "✓ 草莓奶昔粉 + 暖阳高光",
        editorLine3: "→ 鼠标直接穿透小女仆点击编辑",
        editorLine4: "// 专注计时依然清晰可见",
      },
      act3: {
        badge: "下午茶与换装衣橱",
        titleTop: "奉上热茶，换身便服",
        titleHighlight: "一起偷个小懒",
        wardrobePill: "支持 .zip 主题换装包自由扩充",
        closetTitle: "女仆换装小衣橱 · 随心情一键换装",
        maidLabel: "章鱼女仆装",
        casualLabel: "日常针织便服",
        magicRibbon: "星光一键换装",
        polaroid1Badge: "游戏小憩彩蛋",
        polaroid1Caption: "长休时间！盘腿打一局掌机~",
        polaroid1Foot: "★ 长休随机触发彩蛋",
        polaroid2Badge: "绘本午睡彩蛋",
        polaroid2Caption: "靠在星星软枕上翻翻绘本~",
        polaroid2Foot: "★ 绘本与星枕双版本彩蛋",
      },
      act4: {
        badge: "雨夜专注小窝",
        titleTop: "细雨与暖炉声里，",
        titleHighlight: "攒满今日小番茄",
        tasksHeader: "今日小番茄清单",
        tasksTip: "✦ 点击勾选体验：每完成一轮陪伴，自动点亮饱满小番茄！",
        nightBubble: "“夜深细雨的时候，最适合安静陪你进入心流啦~”",
        flowBadge: "心流",
        ambientHeader: "小屋环境声景魔法",
        preset0: "雨夜书房",
        preset1: "暖炉木屋",
        preset2: "静谧咖啡馆",
        mixingLabel: "正在编织 · 三层治愈声景",
        mixingSummary: "细雨绵绵 + 壁炉柴火 + 轻柔微风",
        track0: "窗外细雨绵绵",
        track1: "壁炉柴火噼啪",
        track2: "林间轻柔微风",
        breathPhase: "4-7-8 轻柔呼吸放松",
        breathHint: "慢慢吸气 4 秒… 给眼睛放个小假",
        breathHints: [
          "慢慢吸气 4 秒… 给眼睛放个小假",
          "轻柔屏息 7 秒… 让思绪安静沉淀",
          "缓缓呼气 8 秒… 舒展双肩放松呼吸",
        ],
        breathIn: "4秒 吸气",
        breathHold: "7秒 屏息",
        breathOut: "8秒 呼气",
      },
      act5: {
        badge: "好感度与收集图鉴",
        titleTop: "每一轮温暖陪伴，",
        titleHighlight: "都在加深你们的羁绊",
        clearBanner: "专注回合大成功！",
        bubble: "心有灵犀的满级羁绊！以后也让我一直守在你的桌面吧~",
        bondLevel: "Lv.5",
        bondName: "心有灵犀",
        streakBadge: "连续陪伴 7 天",
        xpLabel: "羁绊好感度 MAX · 500 / 500",
        unlock0: "早/午/晚/深夜问候",
        unlock1: "Lv.5 专属心动台词",
        unlock2: "节日与羁绊彩蛋",
        trophyHeader: "成就奖章图鉴 · 6 / 6 全点亮",
        totalSummary: "累计收获 108 颗番茄 · 陪伴 45 小时",
        heatmapTitle: "✿ 近 90 天樱花陪伴足迹",
        less: "少",
        more: "多",
        t0Name: "初遇",
        t0Desc: "完成第 1 轮专注",
        t1Name: "晨光伴读",
        t1Desc: "清晨开启元气陪伴",
        t2Name: "深夜守望",
        t2Desc: "静夜灯下的温柔守护",
        t3Name: "心流潜行",
        t3Desc: "沉浸单轮超长专注",
        t4Name: "七日之约",
        t4Desc: "连续 7 天默契打卡",
        t5Name: "百炼成钢",
        t5Desc: "累计达成 100 轮陪伴",
      },
      shots: {
        badge: "真实软件实机画面",
        titleTop: "所见即所得，",
        titleHighlight: "每一处界面都同样用心",
        zoom: "点击放大",
        s0Title: "专注模式",
        s0Desc: "透明悬浮窗与原生倒计时胶囊，支持专注标签与本轮小记。",
        s1Title: "休息模式",
        s1Desc: "奉上热茶与健康微提醒，温和衔接 4-7-8 呼吸与远眺休息。",
        s2Title: "迷你胶囊",
        s2Desc: "紧凑型眨眼小头像，支持不透明度调节与点击穿透模式。",
        s3Title: "设置与主题选择",
        s3Desc: "可视化主题卡片、一键导入 .zip 换装包、白噪音与场景预设。",
        s4Title: "动作与动画调试台",
        s4Desc: "内置 VP9 透明通道过渡预览、逐帧步进与脚底锚点校验工具。",
        s5Title: "统计、热力图与记录",
        s5Desc: "今日目标环、90 天专注热力图、周复盘与 Markdown / CSV 导出。",
      },
      act6: {
        topChip: "治愈系桌面陪伴番茄钟",
        slogan: "住进桌角的章鱼小女仆 · 陪你度过每一段专注时光",
        ctaPrimary: "Windows 免费开源下载",
        outfitLeft: "经典章鱼女仆",
        outfitRight: "日常针织卫衣",
      },
      footer: {
        copy: "Maidoro · 开源代码 GPL-3.0-or-later · 原创角色美术 CC BY-NC-SA 4.0",
        releases: "Releases 下载",
        repo: "GitHub 仓库",
        plugins: "本地 API 与插件文档",
      },
      pokeLines: [
        "呀，会痒的啦~ 我在认真帮你看时间呢！",
        "主人再戳脸颊要变成草莓麻薯啦~",
        "呜哇！触手都害羞得打结了啦！",
        "好啦好啦，戳完这下要乖乖继续专注哦~",
      ],
      heroPokeLines: [
        "呀！主人突然戳我干嘛啦~",
        "嘿嘿，被摸头的话专注能量 +100%！",
        "我在认真守着倒计时呢，主人加油呀~",
      ],
      nookTasks: [
        { title: "完成女仆茶会插画线稿", tag: "#画画", est: 3, done: 3, completed: true },
        { title: "整理本周阅读手账笔记", tag: "#阅读", est: 3, done: 2, completed: false, active: true },
        { title: "睡前温习 20 个新单词", tag: "#学习", est: 2, done: 0, completed: false },
      ],
    },
    en: {
      pageTitle: "Maidoro — Cozy Desktop Pomodoro Companion",
      pageDescription:
        "Maidoro is a cozy cross-platform octopus maid desktop pet pomodoro timer (Windows / macOS / Linux) with a frameless transparent overlay, VP9 alpha transitions, ambient sound mixer and 100% local open-source runtime.",
      ogTitle: "Maidoro — Cozy Desktop Pomodoro Companion",
      ogDescription:
        "A frameless transparent maid living in the corner of your screen, turning every focus round into a warm daily ritual. Open-source desktop pet pomodoro, 100% local.",
      nav: {
        hero: "Companion",
        physics: "Pet Physics",
        wardrobe: "Wardrobe",
        night: "Night Nook",
        bond: "Bond & Badges",
        shots: "Screenshots",
        download: "Download",
        pauseMotion: "Pause Motion",
        resumeMotion: "Resume Motion",
      },
      a11y: {
        mainNav: "Main navigation",
        langToggle: "Switch language: 中文 / EN",
        pokeDemo: "Poke Maidoro's cheek",
        outfitSelector: "Outfit selector",
        ambientPresets: "Ambient soundscape presets",
        nookProgress: "Today's Pomodoro focus progress",
        bondProgress: "Bond affinity progress",
        sakuraHeatmap: "90-day focus heatmap",
        lightboxClose: "Close screenshot preview",
        lightboxPrev: "Previous screenshot",
        lightboxNext: "Next screenshot",
      },
      act1: {
        badge: "COZY DESK COMPANION",
        titleTop: "Ding-Dong! Meet Your",
        titleHighlight: "Tiny Octopus Maid",
        subtitle: "Floating borderlessly in your screen corner, turning every focus session into a warm daily ritual.",
        pill1: "Frameless Transparent Pet",
        pill2: "One-Tap 25m Cozy Focus",
        ritualTitle: "Today's Cozy Desk Ritual",
        ritualBadge: "VP9 Alpha · Zero Clutter",
        stat1: "Focus Round",
        stat2: "Warm Tea Rest",
        stat3: "Local & Private",
        deskWindowTitle: "afternoon-sketchbook.md",
        deskHeading: "Today's Cozy Goals & Ideas",
        deskLine1: "Organize strawberry-milk color swatches for character sheets",
        deskLine2: "Steep a cup of Earl Grey & finish two clean line-art rounds",
        deskLine3: "Take a 20-20-20 eye-rest break whenever Maidoro chimes~",
        deskTodoDone: "Build pastel palette board",
        deskTodoActive: "Draw chibi octopus sticker pack",
        memoTitle: "Tea Memo",
        memoBody: "20-20-20 eye rest after this line-art round ♪",
        doodleLabel: "Chibi Doodle #04",
        bubble: "Master, I'll stay right here with you for this focus round~",
        bubblePaused: "Take a quick breather! Tap the capsule whenever you're ready~",
        pokeHint: "Poke me ✦",
        phaseBadge: "Focus",
        phasePaused: "Paused",
        tagBadge: "#Art & Notes",
      },
      act2: {
        badge: "LIVELY PET PHYSICS",
        titleTop: "Poke to Blush,",
        titleHighlight: "Pick Up to Spin~",
        card1Tag: "Cheek Poke · Heart Burst",
        card1Bubble: "Kyaa, that tickles~ I'm seriously watching the clock for you!",
        card2Tag: "Free Drag & Drop",
        card2Heading: "Place Her in Any Cozy Corner",
        card2Sub: "Dizzy swirl eyes & bouncy landing",
        dragDropAction: "Drop for Bouncy Landing ↓",
        dragLiftAction: "Pick Up & Spin ↑",
        card3Tag: "Animated Mini Badge",
        card3Sub: "Click-through ghost mode for zero distraction",
        card3GhostChip: "Click-Through ON",
        card3SolidChip: "Interactive Solid Mode",
        ghostPercent: "65% Ghost",
        solidPercent: "100% Solid",
        ghostToggleOff: "Preview Solid Mode",
        ghostToggleOn: "Enable Ghost Mode",
        editorTitle: "cozy_notes.md",
        editorLine1: "# Character Palette v2",
        editorLine2: "✓ Soft blush & warm sunlight",
        editorLine3: "→ Click right through the pet!",
        editorLine4: "// Timer stays softly visible",
      },
      act3: {
        badge: "TEA BREAK & WARDROBE",
        titleTop: "Warm Tea & Comfy Outfits",
        titleHighlight: "for Sweet Little Breaks",
        wardrobePill: "Expandable with custom .zip outfit packs",
        closetTitle: "Cozy Outfit Closet · Live Hot-Reload",
        maidLabel: "Pink Maid Outfit",
        casualLabel: "Cozy Casual Knit",
        magicRibbon: "WARDROBE SWITCH!",
        polaroid1Badge: "Gamer Break Easter Egg",
        polaroid1Caption: "Long break! Sneaking in a handheld console match~",
        polaroid1Foot: "★ Long Break Surprise",
        polaroid2Badge: "Storybook Nap Variant",
        polaroid2Caption: "Daydreaming on a star pillow with a picture book",
        polaroid2Foot: "★ Cozy Storytime Variant",
      },
      act4: {
        badge: "RAINY NIGHT FOCUS NOOK",
        titleTop: "Soft Rain, Warm Hearth &",
        titleHighlight: "Ripe Daily Pomodoros",
        tasksHeader: "Today's Pomodoro Basket",
        tasksTip: "✦ Click any task: each completed round lights up ripe tomatoes!",
        nightBubble: "“Rainy nights are made for cozy deep flow~”",
        flowBadge: "Flow",
        ambientHeader: "Room Soundscape Mixer",
        preset0: "Rainy Study",
        preset1: "Cozy Cabin",
        preset2: "Quiet Café",
        mixingLabel: "NOW MIXING · 3 LAYERS",
        mixingSummary: "Rain + Hearth + Soft Breeze",
        track0: "Gentle Window Rain",
        track1: "Warm Fireplace Crackle",
        track2: "Soft Forest Breeze",
        breathPhase: "4-7-8 Gentle Breathing",
        breathHint: "Inhale softly for 4s… let your eyes unwind",
        breathHints: [
          "Inhale softly for 4s… let your eyes unwind",
          "Hold gently for 7s… let your mind settle",
          "Exhale slowly for 8s… relax your shoulders",
        ],
        breathIn: "4s In",
        breathHold: "7s Hold",
        breathOut: "8s Out",
      },
      act5: {
        badge: "BOND & TROPHY COLLECTION",
        titleTop: "Grow Closer Together,",
        titleHighlight: "One Round at a Time",
        clearBanner: "ROUND CLEAR!",
        bubble: "Max Bond reached! Let me keep cheering you on from your desk forever~",
        bondLevel: "Lv.5",
        bondName: "Kindred Spirits",
        streakBadge: "7-Day Cozy Streak",
        xpLabel: "BOND AFFINITY MAX · 500 / 500",
        unlock0: "Morning-to-Night Greetings",
        unlock1: "Lv.5 Secret Lines",
        unlock2: "Festival Easter Eggs",
        trophyHeader: "Achievement Badges · 6 / 6 Unlocked",
        totalSummary: "108 Pomodoros · 45h Together",
        heatmapTitle: "✿ 90-Day Sakura Focus Footprints",
        less: "Less",
        more: "More",
        t0Name: "First Hello",
        t0Desc: "Complete your 1st focus round",
        t1Name: "Morning Glow",
        t1Desc: "Start an early sunny session",
        t2Name: "Night Watch",
        t2Desc: "Quiet late-night companionship",
        t3Name: "Deep Flow",
        t3Desc: "Unbroken deep-flow marathon",
        t4Name: "7-Day Promise",
        t4Desc: "Focus 7 days in a row together",
        t5Name: "100 Tomatoes",
        t5Desc: "Harvest 100 cozy rounds",
      },
      shots: {
        badge: "REAL APP SCREENSHOTS",
        titleTop: "What You See Is Real,",
        titleHighlight: "Crafted Down to Every Pixel",
        zoom: "Zoom",
        s0Title: "Focus Mode",
        s0Desc: "Borderless transparent pet with native timer capsule, tags, and session notes.",
        s1Title: "Break Mode",
        s1Desc: "Warm tea break with gentle 4-7-8 breathing and 20-20-20 eye-rest nudges.",
        s2Title: "Mini Capsule",
        s2Desc: "Compact blinking avatar with adjustable opacity and click-through ghost mode.",
        s3Title: "Settings & Themes",
        s3Desc: "Visual theme cards, one-click .zip outfit import, soundscapes, and focus presets.",
        s4Title: "Motion Inspector",
        s4Desc: "Built-in VP9 alpha transition preview, frame stepping, and foot-anchor overlay.",
        s5Title: "Stats & 90-Day Heatmap",
        s5Desc: "Daily goal ring, 90-day focus heatmap, weekly review, and Markdown / CSV export.",
      },
      act6: {
        topChip: "COZY DESKTOP POMODORO COMPANION",
        slogan: "A Tiny Octopus Maid on Your Desk, Cheering On Every Cozy Round",
        ctaPrimary: "Free & Open Source for Windows",
        outfitLeft: "Classic Pink Maid",
        outfitRight: "Cozy Casual Hoodie",
      },
      footer: {
        copy: "Maidoro · Code GPL-3.0-or-later · Original Character Art CC BY-NC-SA 4.0",
        releases: "Releases",
        repo: "GitHub Repo",
        plugins: "Local API & Plugins Docs",
      },
      pokeLines: [
        "Kyaa, that tickles~ I'm seriously watching the clock for you!",
        "Keep poking and my cheeks will turn into strawberry mochi~",
        "Whoa! My tentacles are getting tangled from blushing!",
        "Okay okay, one last poke then back to cozy focus~",
      ],
      heroPokeLines: [
        "Kyaa! Why the sudden cheek poke, Master~",
        "Hehe, headpats boost focus power by +100%!",
        "I'm keeping a close eye on the clock for you~",
      ],
      nookTasks: [
        { title: "Finish tea-party chibi line art", tag: "#Drawing", est: 3, done: 3, completed: true },
        { title: "Write weekly reading journal notes", tag: "#Reading", est: 3, done: 2, completed: false, active: true },
        { title: "Review 20 cozy vocab flashcards", tag: "#Study", est: 2, done: 0, completed: false },
      ],
    },
  };

  const SAKURA_HEATMAP = [
    [1, 0, 1], [0, 1, 0], [1, 2, 0], [0, 0, 1], [2, 1, 1], [1, 0, 2], [0, 1, 1], [2, 2, 0],
    [1, 1, 2], [0, 2, 3], [2, 3, 1], [3, 2, 0], [0, 1, 2], [2, 2, 3], [3, 1, 1], [1, 0, 0],
    [2, 3, 2], [3, 4, 2], [2, 1, 0], [0, 2, 2], [3, 3, 1], [2, 2, 3], [4, 3, 2], [1, 0, 2],
    [2, 3, 3], [3, 2, 1], [0, 2, 3], [3, 3, 2], [2, 4, 3], [3, 3, 4], [4, 3, 3], [3, 4, 4],
    [4, 4, 3], [4, 4, 4],
  ];
  const SAKURA_PALETTE = ["#F5EBF0", "#FAD3E1", "#F7ACC5", "#F280A3", "#E4527F"];

  const AMBIENT_PRESETS = [
    { values: [74, 58, 34], zh: "细雨绵绵 + 壁炉柴火 + 轻柔微风", en: "Rain + Hearth + Soft Breeze" },
    { values: [22, 88, 46], zh: "暖炉噼啪为主 + 林间微风轻拂", en: "Crackling Hearth + Gentle Breeze" },
    { values: [52, 30, 68], zh: "窗边雨雾 + 柔和微风咖啡馆", en: "Window Rain + Quiet Café Breeze" },
  ];

  const SCREENSHOTS = [
    { src: "screenshots/focus.png", titleKey: "shots.s0Title", descKey: "shots.s0Desc" },
    { src: "screenshots/break.png", titleKey: "shots.s1Title", descKey: "shots.s1Desc" },
    { src: "screenshots/mini.png", titleKey: "shots.s2Title", descKey: "shots.s2Desc" },
    { src: "screenshots/settings.png", titleKey: "shots.s3Title", descKey: "shots.s3Desc" },
    { src: "screenshots/motion.png", titleKey: "shots.s4Title", descKey: "shots.s4Desc" },
    { src: "screenshots/stats.png", titleKey: "shots.s5Title", descKey: "shots.s5Desc" },
  ];

  const state = {
    locale: "zh-CN",
    timerRunning: true,
    timerSeconds: 24 * 60 + 58,
    heroPokeCount: 0,
    heroPokeResetId: null,
    pokeCombo: 3,
    dragLifted: true,
    ghostMode: true,
    activeOutfit: "maid",
    activePreset: 0,
    nookCompleted: [true, false, false],
    breathStep: 0,
    breathIntervalId: null,
    motionPaused: false,
    lightboxIndex: 0,
    lightboxOpen: false,
    lightboxTrigger: null,
  };

  /* ==========================================================================
     Shared Accessibility Helpers
     ========================================================================== */
  function setTogglePressed(el, pressed) {
    if (!el) return;
    el.setAttribute("aria-pressed", String(Boolean(pressed)));
  }

  function setToggleGroupPressed(elements, predicate) {
    elements.forEach((el, idx) => {
      setTogglePressed(el, Boolean(predicate(el, idx)));
    });
  }

  function createTablistController(tablistEl, { getValue, onSelect }) {
    if (!tablistEl) {
      return { sync() {} };
    }
    const tabs = Array.from(tablistEl.querySelectorAll('[role="tab"]'));

    function sync(activeValue, { focus = false } = {}) {
      let activeTab = null;
      tabs.forEach((tab) => {
        const isActive = getValue(tab) === activeValue;
        tab.classList.toggle("is-active", isActive);
        tab.setAttribute("aria-selected", String(isActive));
        tab.setAttribute("tabindex", isActive ? "0" : "-1");
        if (isActive) activeTab = tab;
      });
      if (activeTab) {
        const panelId = activeTab.getAttribute("aria-controls");
        const panel = panelId ? document.getElementById(panelId) : null;
        if (panel && activeTab.id) {
          panel.setAttribute("aria-labelledby", activeTab.id);
        }
        if (focus) activeTab.focus();
      }
    }

    tabs.forEach((tab) => {
      tab.addEventListener("click", () => {
        onSelect(getValue(tab), { focus: false });
      });
    });

    tablistEl.addEventListener("keydown", (ev) => {
      if (!tabs.length) return;
      const currentIdx = tabs.indexOf(document.activeElement);
      if (currentIdx === -1) return;

      let nextIdx = null;
      if (ev.key === "ArrowRight") {
        nextIdx = (currentIdx + 1) % tabs.length;
      } else if (ev.key === "ArrowLeft") {
        nextIdx = (currentIdx - 1 + tabs.length) % tabs.length;
      } else if (ev.key === "Home") {
        nextIdx = 0;
      } else if (ev.key === "End") {
        nextIdx = tabs.length - 1;
      }

      if (nextIdx !== null) {
        ev.preventDefault();
        onSelect(getValue(tabs[nextIdx]), { focus: true });
      }
    });

    return { sync };
  }

  function lookup(obj, path) {
    return path.split(".").reduce((acc, part) => (acc ? acc[part] : undefined), obj);
  }

  function t(path) {
    return lookup(I18N[state.locale], path) ?? path;
  }

  function isMotionReduced() {
    return state.motionPaused || window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  }

  function spawnParticles(x, y, symbols) {
    if (isMotionReduced()) return;
    symbols.forEach((sym, i) => {
      const el = document.createElement("span");
      el.className = "float-particle";
      el.textContent = sym;
      el.style.left = `${x + (i - (symbols.length - 1) / 2) * 26}px`;
      el.style.top = `${y - 8 - (i % 2) * 10}px`;
      el.style.color = i % 2 === 0 ? "#F27B9B" : "#FFD166";
      document.body.appendChild(el);
      window.setTimeout(() => el.remove(), 880);
    });
  }

  function triggerJelly(el) {
    if (!el || isMotionReduced()) return;
    el.classList.remove("is-jelly");
    void el.offsetWidth;
    el.classList.add("is-jelly");
  }

  /* ==========================================================================
     1. Language Switcher
     ========================================================================== */
  function setMeta(selector, value) {
    const el = document.querySelector(selector);
    if (el && typeof value === "string") el.setAttribute("content", value);
  }

  function applyLocale() {
    const dict = I18N[state.locale];
    document.documentElement.lang = state.locale;
    document.title = dict.pageTitle;
    setMeta('meta[name="description"]', dict.pageDescription);
    setMeta('meta[property="og:title"]', dict.ogTitle);
    setMeta('meta[property="og:description"]', dict.ogDescription);
    setMeta('meta[name="twitter:title"]', dict.ogTitle);
    setMeta('meta[name="twitter:description"]', dict.ogDescription);
    setMeta('meta[property="og:locale"]', state.locale === "zh-CN" ? "zh_CN" : "en_US");

    document.querySelectorAll("[data-i18n]").forEach((el) => {
      const key = el.getAttribute("data-i18n");
      const val = lookup(dict, key);
      if (typeof val === "string") {
        el.textContent = val;
      }
    });

    document.querySelectorAll("[data-i18n-aria-label]").forEach((el) => {
      const key = el.getAttribute("data-i18n-aria-label");
      const val = lookup(dict, key);
      if (typeof val === "string") {
        el.setAttribute("aria-label", val);
      }
    });

    document.querySelectorAll(".lang-toggle .lang-opt").forEach((opt) => {
      opt.classList.toggle("is-active", opt.getAttribute("data-lang") === state.locale);
    });

    updateMotionToggleUI();
    updateHeroTimerUI();
    updatePokeComboUI();
    updateDragUI();
    updateGhostUI();
    renderNookTasks();
    updateMixerSummary();
    updateBreathUI();
    updateHeatmapTitles();
    if (state.lightboxOpen) updateLightboxUI();
  }

  const langToggle = document.getElementById("langToggle");
  if (langToggle) {
    langToggle.addEventListener("click", () => {
      state.locale = state.locale === "zh-CN" ? "en" : "zh-CN";
      applyLocale();
    });
  }

  /* ==========================================================================
     2. Hero Interactive Timer, Pet Poke & Notebook Todos
     ========================================================================== */
  const heroTimerBtn = document.getElementById("heroTimerBtn");
  const heroTimerDigits = document.getElementById("heroTimerDigits");
  const heroTimerPhase = document.getElementById("heroTimerPhase");
  const heroTimerRing = document.getElementById("heroTimerRing");
  const heroPetBtn = document.getElementById("heroPetBtn");
  const heroPetImg = document.getElementById("heroPetImg");
  const heroBubbleText = document.getElementById("heroBubbleText");

  function updateHeroTimerUI() {
    if (!heroTimerDigits || !heroTimerPhase || !heroTimerBtn || !heroTimerRing) return;
    const mins = Math.floor(state.timerSeconds / 60);
    const secs = state.timerSeconds % 60;
    heroTimerDigits.textContent = `${String(mins).padStart(2, "0")}:${String(secs).padStart(2, "0")}`;
    heroTimerBtn.classList.toggle("is-paused", !state.timerRunning);
    setTogglePressed(heroTimerBtn, state.timerRunning);
    heroTimerPhase.textContent = state.timerRunning ? t("act1.phaseBadge") : t("act1.phasePaused");

    const progress = 1 - state.timerSeconds / (25 * 60);
    const offset = Math.max(0, Math.min(150.8, 150.8 * (1 - progress * 0.78 - 0.22)));
    heroTimerRing.setAttribute("stroke-dashoffset", offset.toFixed(1));
    heroTimerRing.setAttribute("stroke", state.timerRunning ? "#F27B9B" : "#49C6C6");
  }

  if (heroTimerBtn) {
    heroTimerBtn.addEventListener("click", () => {
      state.timerRunning = !state.timerRunning;
      updateHeroTimerUI();
      if (heroPetImg) {
        heroPetImg.src = state.timerRunning
          ? "assets/sprites/pink-maid/focus.webp"
          : "assets/sprites/pink-maid/idle.webp";
        triggerJelly(heroPetImg);
      }
      if (heroBubbleText) {
        heroBubbleText.textContent = state.timerRunning ? t("act1.bubble") : t("act1.bubblePaused");
      }
    });
  }

  window.setInterval(() => {
    if (!state.timerRunning) return;
    state.timerSeconds = state.timerSeconds > 1 ? state.timerSeconds - 1 : 25 * 60;
    updateHeroTimerUI();
  }, 1000);

  if (heroPetBtn && heroPetImg) {
    heroPetBtn.addEventListener("click", (ev) => {
      state.heroPokeCount += 1;
      const lines = I18N[state.locale].heroPokeLines;
      if (heroBubbleText) {
        heroBubbleText.textContent = lines[state.heroPokeCount % lines.length];
      }
      heroPetImg.src = "assets/sprites/pink-maid/poke.webp";
      triggerJelly(heroPetImg);
      const rect = heroPetBtn.getBoundingClientRect();
      spawnParticles(ev.clientX || rect.left + rect.width / 2, ev.clientY || rect.top + 80, ["♥", "✦", "♥"]);

      if (state.heroPokeResetId) window.clearTimeout(state.heroPokeResetId);
      state.heroPokeResetId = window.setTimeout(() => {
        heroPetImg.src = state.timerRunning
          ? "assets/sprites/pink-maid/focus.webp"
          : "assets/sprites/pink-maid/idle.webp";
      }, 1500);
    });
  }

  document.querySelectorAll("[data-desk-todo]").forEach((btn) => {
    setTogglePressed(btn, btn.classList.contains("is-done"));
    btn.addEventListener("click", () => {
      const done = btn.classList.toggle("is-done");
      setTogglePressed(btn, done);
      const box = btn.querySelector(".todo-box");
      if (box) box.textContent = done ? "✓" : "";
    });
  });

  /* ==========================================================================
     3. Act 2: Poke Combo, Drag/Drop & Mini Ghost Mode
     ========================================================================== */
  const pokeDemoBtn = document.getElementById("pokeDemoBtn");
  const pokeDemoImg = document.getElementById("pokeDemoImg");
  const pokeComboBadge = document.getElementById("pokeComboBadge");
  const pokeDemoBubble = document.getElementById("pokeDemoBubble");

  function updatePokeComboUI() {
    if (!pokeComboBadge) return;
    pokeComboBadge.textContent =
      state.locale === "zh-CN" ? `连戳 ×${state.pokeCombo}!` : `COMBO ×${state.pokeCombo}!`;
  }

  if (pokeDemoBtn) {
    pokeDemoBtn.addEventListener("click", (ev) => {
      state.pokeCombo += 1;
      updatePokeComboUI();
      triggerJelly(pokeDemoImg);
      if (pokeComboBadge) {
        pokeComboBadge.classList.add("is-pop");
        window.setTimeout(() => pokeComboBadge.classList.remove("is-pop"), 180);
      }
      if (pokeDemoBubble) {
        const lines = I18N[state.locale].pokeLines;
        pokeDemoBubble.textContent = `“${lines[(state.pokeCombo - 3) % lines.length]}”`;
      }
      const rect = pokeDemoBtn.getBoundingClientRect();
      spawnParticles(ev.clientX || rect.left + rect.width / 2, ev.clientY || rect.top + 80, ["♥", "✦", "♥"]);
    });
  }

  const dragSpriteWrap = document.getElementById("dragSpriteWrap");
  const dragDemoImg = document.getElementById("dragDemoImg");
  const dragToggleBtn = document.getElementById("dragToggleBtn");

  function updateDragUI() {
    if (!dragSpriteWrap || !dragDemoImg || !dragToggleBtn) return;
    dragSpriteWrap.classList.toggle("is-lifted", state.dragLifted);
    dragDemoImg.src = state.dragLifted
      ? "assets/sprites/pink-maid/drag.webp"
      : "assets/sprites/pink-maid/idle.webp";
    dragToggleBtn.textContent = state.dragLifted ? t("act2.dragDropAction") : t("act2.dragLiftAction");
    setTogglePressed(dragToggleBtn, state.dragLifted);
  }

  function toggleDragState() {
    state.dragLifted = !state.dragLifted;
    updateDragUI();
    if (!state.dragLifted) triggerJelly(dragDemoImg);
  }

  if (dragToggleBtn) dragToggleBtn.addEventListener("click", toggleDragState);
  if (dragSpriteWrap) dragSpriteWrap.addEventListener("click", toggleDragState);

  const miniGhostBadge = document.getElementById("miniGhostBadge");
  const ghostToggleBtn = document.getElementById("ghostToggleBtn");
  const ghostStatusPill = document.getElementById("ghostStatusPill");
  const ghostOpacityLabel = document.getElementById("ghostOpacityLabel");

  function updateGhostUI() {
    if (!miniGhostBadge || !ghostToggleBtn || !ghostStatusPill || !ghostOpacityLabel) return;
    miniGhostBadge.classList.toggle("is-ghost", state.ghostMode);
    ghostStatusPill.textContent = state.ghostMode ? t("act2.card3GhostChip") : t("act2.card3SolidChip");
    ghostOpacityLabel.textContent = state.ghostMode ? t("act2.ghostPercent") : t("act2.solidPercent");
    ghostToggleBtn.textContent = state.ghostMode ? t("act2.ghostToggleOff") : t("act2.ghostToggleOn");
    setTogglePressed(ghostToggleBtn, state.ghostMode);
  }

  if (ghostToggleBtn) {
    ghostToggleBtn.addEventListener("click", () => {
      state.ghostMode = !state.ghostMode;
      updateGhostUI();
    });
  }

  /* ==========================================================================
     4. Act 3: Wardrobe Switcher
     ========================================================================== */
  const wardrobeTablist = document.querySelector(".wardrobe-tabs");
  const outfitSlots = document.querySelectorAll("[data-outfit-slot]");
  const magicSwitchBtn = document.getElementById("magicSwitchBtn");

  const wardrobeTabsController = createTablistController(wardrobeTablist, {
    getValue: (tab) => tab.getAttribute("data-outfit"),
    onSelect: (outfit, opts) => setOutfit(outfit, opts),
  });

  function setOutfit(outfit, { focus = false } = {}) {
    state.activeOutfit = outfit;
    wardrobeTabsController.sync(outfit, { focus });
    outfitSlots.forEach((slot) => {
      const active = slot.getAttribute("data-outfit-slot") === outfit;
      slot.classList.toggle("is-selected", active);
      slot.classList.toggle("is-dimmed", !active);
      if (active) triggerJelly(slot.querySelector("img"));
    });
  }

  outfitSlots.forEach((slot) => {
    slot.addEventListener("click", () => setOutfit(slot.getAttribute("data-outfit-slot")));
    slot.addEventListener("keydown", (ev) => {
      if (ev.key === "Enter" || ev.key === " ") {
        ev.preventDefault();
        setOutfit(slot.getAttribute("data-outfit-slot"));
      }
    });
  });
  if (magicSwitchBtn) {
    magicSwitchBtn.addEventListener("click", (ev) => {
      setOutfit(state.activeOutfit === "maid" ? "casual" : "maid");
      const rect = magicSwitchBtn.getBoundingClientRect();
      spawnParticles(ev.clientX || rect.left + rect.width / 2, ev.clientY || rect.top, ["✦", "★", "✦"]);
    });
  }

  /* ==========================================================================
     5. Act 4: Rainy Night Tasks, Soundscape Presets & 4-7-8 Breathing
     ========================================================================== */
  const nookTaskList = document.getElementById("nookTaskList");
  const nookHarvestCount = document.getElementById("nookHarvestCount");
  const nookMinutesLabel = document.getElementById("nookMinutesLabel");
  const nookRatioLabel = document.getElementById("nookRatioLabel");
  const nookProgressBar = document.getElementById("nookProgressBar");
  const nookProgressFill = document.getElementById("nookProgressFill");

  function renderNookTasks() {
    if (!nookTaskList) return;
    const tasks = I18N[state.locale].nookTasks;
    nookTaskList.innerHTML = "";

    let harvested = 0;
    let totalEst = 0;

    tasks.forEach((task, idx) => {
      const isCompleted = state.nookCompleted[idx];
      const doneCount = isCompleted ? task.est : idx === 1 ? 2 : 0;
      harvested += doneCount;
      totalEst += task.est;

      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `nook-task-item${isCompleted ? " is-completed" : ""}${!isCompleted && task.active ? " is-active" : ""}`;
      setTogglePressed(btn, isCompleted);

      let tomatoesHtml = "";
      for (let i = 0; i < task.est; i++) {
        const filled = i < doneCount;
        tomatoesHtml += `<svg width="18" height="18" aria-hidden="true"><use href="#${filled ? "icon-tomato" : "icon-tomato-empty"}" /></svg>`;
      }

      btn.innerHTML = `
        <div class="nook-task-top">
          <span class="nook-check">${isCompleted ? "✓" : ""}</span>
          <span class="nook-task-title">${task.title}</span>
        </div>
        <div class="nook-task-bot">
          <span class="nook-task-tag">${task.tag}</span>
          <span class="nook-tomatoes" aria-hidden="true">${tomatoesHtml}</span>
        </div>
      `;

      btn.addEventListener("click", () => {
        state.nookCompleted[idx] = !state.nookCompleted[idx];
        renderNookTasks();
      });

      nookTaskList.appendChild(btn);
    });

    const minutes = harvested * 25;
    const pct = Math.min(100, (harvested / totalEst) * 100);
    if (nookHarvestCount) {
      nookHarvestCount.textContent =
        state.locale === "zh-CN" ? `已收获 ${harvested} 颗` : `${harvested} Harvested`;
    }
    if (nookMinutesLabel) {
      nookMinutesLabel.textContent =
        state.locale === "zh-CN" ? `✦ 今晚已专注 ${minutes} 分钟` : `✦ ${minutes}m Focused Tonight`;
    }
    if (nookRatioLabel) {
      nookRatioLabel.textContent =
        state.locale === "zh-CN" ? `${harvested} / ${totalEst} 颗小番茄` : `${harvested} / ${totalEst} Pomodoros`;
    }
    if (nookProgressFill) {
      nookProgressFill.style.width = `${pct}%`;
    }
    if (nookProgressBar) {
      nookProgressBar.setAttribute("aria-valuenow", String(Math.round(pct)));
    }
  }

  const presetBtns = document.querySelectorAll(".preset-btn");
  const rangeInputs = [
    document.getElementById("rangeTrack0"),
    document.getElementById("rangeTrack1"),
    document.getElementById("rangeTrack2"),
  ];
  const valLabels = [
    document.getElementById("valTrack0"),
    document.getElementById("valTrack1"),
    document.getElementById("valTrack2"),
  ];
  const mixerActiveSummary = document.getElementById("mixerActiveSummary");

  function updateMixerSummary() {
    if (!mixerActiveSummary) return;
    const p = AMBIENT_PRESETS[state.activePreset];
    if (p) {
      mixerActiveSummary.textContent = state.locale === "zh-CN" ? p.zh : p.en;
    }
  }

  function applyPreset(idx) {
    state.activePreset = idx;
    const preset = AMBIENT_PRESETS[idx];
    presetBtns.forEach((btn) => {
      btn.classList.toggle("is-active", Number(btn.getAttribute("data-preset")) === idx);
    });
    setToggleGroupPressed(presetBtns, (btn) => Number(btn.getAttribute("data-preset")) === idx);
    preset.values.forEach((val, i) => {
      if (rangeInputs[i]) rangeInputs[i].value = String(val);
      if (valLabels[i]) valLabels[i].textContent = `${val}%`;
    });
    updateMixerSummary();
  }

  presetBtns.forEach((btn) => {
    btn.addEventListener("click", () => applyPreset(Number(btn.getAttribute("data-preset"))));
  });

  rangeInputs.forEach((input, i) => {
    if (!input) return;
    input.addEventListener("input", () => {
      if (valLabels[i]) valLabels[i].textContent = `${input.value}%`;
    });
  });

  const breathPills = document.querySelectorAll("[data-breath-step]");
  const breathHintText = document.getElementById("breathHintText");
  const motionToggle = document.getElementById("motionToggle");
  const motionToggleLabel = document.getElementById("motionToggleLabel");

  function updateBreathUI() {
    breathPills.forEach((pill) => {
      pill.classList.toggle("is-active", Number(pill.getAttribute("data-breath-step")) === state.breathStep);
    });
    if (breathHintText) {
      const hints = I18N[state.locale].act4.breathHints;
      breathHintText.textContent = hints[state.breathStep] || hints[0];
    }
  }

  function startBreathInterval() {
    if (state.breathIntervalId !== null || state.motionPaused) return;
    state.breathIntervalId = window.setInterval(() => {
      state.breathStep = (state.breathStep + 1) % 3;
      updateBreathUI();
    }, 3200);
  }

  function stopBreathInterval() {
    if (state.breathIntervalId === null) return;
    window.clearInterval(state.breathIntervalId);
    state.breathIntervalId = null;
  }

  function updateMotionToggleUI() {
    if (!motionToggle) return;
    motionToggle.classList.toggle("is-paused", state.motionPaused);
    setTogglePressed(motionToggle, state.motionPaused);
    const icon = motionToggle.querySelector(".motion-toggle-icon");
    if (icon) icon.textContent = state.motionPaused ? "▶" : "❚❚";
    if (motionToggleLabel) {
      motionToggleLabel.textContent = state.motionPaused ? t("nav.resumeMotion") : t("nav.pauseMotion");
    }
  }

  function setMotionPaused(paused) {
    state.motionPaused = Boolean(paused);
    if (state.motionPaused) {
      document.documentElement.setAttribute("data-motion", "paused");
      stopBreathInterval();
    } else {
      document.documentElement.removeAttribute("data-motion");
      startBreathInterval();
    }
    updateMotionToggleUI();
  }

  if (motionToggle) {
    motionToggle.addEventListener("click", () => {
      setMotionPaused(!state.motionPaused);
    });
  }

  setMotionPaused(window.matchMedia("(prefers-reduced-motion: reduce)").matches);

  /* ==========================================================================
     6. Act 5: 90-Day Sakura Heatmap
     ========================================================================== */
  const heatmapEl = document.getElementById("sakuraHeatmap");
  const heatmapCells = [];
  if (heatmapEl) {
    SAKURA_HEATMAP.forEach((colVals) => {
      const col = document.createElement("div");
      col.className = "heatmap-col";
      colVals.forEach((lv) => {
        const cell = document.createElement("span");
        cell.className = "heatmap-cell";
        cell.style.background = SAKURA_PALETTE[lv];
        cell.dataset.level = String(lv);
        col.appendChild(cell);
        heatmapCells.push(cell);
      });
      heatmapEl.appendChild(col);
    });
  }

  function updateHeatmapTitles() {
    heatmapCells.forEach((cell) => {
      const count = Number(cell.dataset.level || 0) * 2;
      cell.title = state.locale === "zh-CN" ? `${count} 颗番茄` : `${count} Pomodoros`;
    });
  }

  /* ==========================================================================
     7. Real Screenshots Lightbox (Native HTML Dialog)
     ========================================================================== */
  const lightbox = document.getElementById("shotLightbox");
  const lightboxImg = document.getElementById("lightboxImg");
  const lightboxCaption = document.getElementById("lightboxCaption");
  const lightboxClose = document.getElementById("lightboxClose");
  const lightboxPrev = document.getElementById("lightboxPrev");
  const lightboxNext = document.getElementById("lightboxNext");

  function updateLightboxUI() {
    const item = SCREENSHOTS[state.lightboxIndex];
    if (!item || !lightboxImg || !lightboxCaption) return;
    lightboxImg.src = item.src;
    lightboxImg.alt = t(item.titleKey);
    lightboxCaption.textContent = `${t(item.titleKey)} — ${t(item.descKey)}`;
  }

  function openLightbox(index, triggerEl) {
    state.lightboxIndex = (index + SCREENSHOTS.length) % SCREENSHOTS.length;
    updateLightboxUI();
    if (!lightbox) return;
    if (!lightbox.open) {
      state.lightboxTrigger = triggerEl || document.activeElement;
      state.lightboxOpen = true;
      lightbox.showModal();
    }
  }

  function closeLightbox() {
    if (!lightbox || !lightbox.open) return;
    lightbox.close();
  }

  document.querySelectorAll("[data-shot-index]").forEach((card) => {
    card.addEventListener("click", () => {
      openLightbox(Number(card.getAttribute("data-shot-index")), card);
    });
  });

  if (lightboxClose) lightboxClose.addEventListener("click", closeLightbox);
  if (lightboxPrev) {
    lightboxPrev.addEventListener("click", () => openLightbox(state.lightboxIndex - 1));
  }
  if (lightboxNext) {
    lightboxNext.addEventListener("click", () => openLightbox(state.lightboxIndex + 1));
  }
  if (lightbox) {
    lightbox.addEventListener("click", (ev) => {
      if (ev.target === lightbox) closeLightbox();
    });
    lightbox.addEventListener("keydown", (ev) => {
      if (!lightbox.open) return;
      if (ev.key === "Tab") {
        const focusables = Array.from(
          lightbox.querySelectorAll('button:not([disabled]), [href], input:not([disabled]), [tabindex]:not([tabindex="-1"])')
        );
        if (focusables.length) {
          const first = focusables[0];
          const last = focusables[focusables.length - 1];
          if (ev.shiftKey && (document.activeElement === first || !lightbox.contains(document.activeElement))) {
            ev.preventDefault();
            last.focus();
          } else if (!ev.shiftKey && document.activeElement === last) {
            ev.preventDefault();
            first.focus();
          }
        }
        return;
      }
      if (ev.key === "ArrowLeft") {
        ev.preventDefault();
        openLightbox(state.lightboxIndex - 1);
      } else if (ev.key === "ArrowRight") {
        ev.preventDefault();
        openLightbox(state.lightboxIndex + 1);
      }
    });
    lightbox.addEventListener("close", () => {
      state.lightboxOpen = false;
      const trigger = state.lightboxTrigger;
      state.lightboxTrigger = null;
      if (trigger && typeof trigger.focus === "function" && trigger.isConnected) {
        trigger.focus();
      }
    });
  }

  /* ==========================================================================
     8. Scroll Reveal Observer
     ========================================================================== */
  const revealEls = document.querySelectorAll(".reveal-on-scroll");
  if ("IntersectionObserver" in window) {
    const io = new IntersectionObserver(
      (entries) => {
        entries.forEach((entry) => {
          if (entry.isIntersecting) {
            entry.target.classList.add("is-visible");
            io.unobserve(entry.target);
          }
        });
      },
      { threshold: 0.12 }
    );
    revealEls.forEach((el) => io.observe(el));
  } else {
    revealEls.forEach((el) => el.classList.add("is-visible"));
  }

  // Initial render
  applyLocale();
})();
