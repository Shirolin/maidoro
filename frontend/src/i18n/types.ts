export type Locale = "en" | "zh-CN" | "zh-TW" | "ja" | "ko";

export type LanguageSetting = "system" | Locale;

export const SUPPORTED_LOCALES: Locale[] = ["en", "zh-CN", "zh-TW", "ja", "ko"];

export interface Messages {
  // App & window titles
  "app.title.pet": string;
  "app.title.settings": string;
  "app.title.note": string;
  "app.title.tasks": string;
  "app.title.breakGuide": string;
  "app.subtitle": string;

  // Language names
  "lang.system": string;
  "lang.en": string;
  "lang.zh-CN": string;
  "lang.zh-TW": string;
  "lang.ja": string;
  "lang.ko": string;

  // Common actions
  "common.cancel": string;
  "common.confirm": string;
  "common.clear": string;
  "common.done": string;
  "common.close": string;
  "common.reset": string;
  "common.resetDefault": string;
  "common.delete": string;
  "common.expand": string;
  "common.collapse": string;
  "common.stop": string;
  "common.play": string;
  "common.pause": string;
  "common.start": string;
  "common.saving": string;
  "common.saved": string;
  "common.saveFailed": string;
  "common.processing": string;
  "common.untagged": string;
  "common.noTag": string;
  "common.all": string;
  "common.minutesShort": string;

  // Phase & status labels
  "phase.focus": string;
  "phase.flow": string;
  "phase.overtime": string;
  "phase.shortBreak": string;
  "phase.longBreak": string;
  "phase.paused": string;

  // Duration & calendar
  "duration.hoursMinutes": string; // "{h}h {m}m"
  "duration.hours": string; // "{h}h"
  "duration.minutes": string; // "{m}m"
  "duration.seconds": string; // "{s}s"
  "weekday.0": string; // Sun
  "weekday.1": string; // Mon
  "weekday.2": string; // Tue
  "weekday.3": string; // Wed
  "weekday.4": string; // Thu
  "weekday.5": string; // Fri
  "weekday.6": string; // Sat
  "weekday.short.1": string; // Mon
  "weekday.short.3": string; // Wed
  "weekday.short.5": string; // Fri
  "weekday.short.0": string; // Sun
  "month.1": string;
  "month.2": string;
  "month.3": string;
  "month.4": string;
  "month.5": string;
  "month.6": string;
  "month.7": string;
  "month.8": string;
  "month.9": string;
  "month.10": string;
  "month.11": string;
  "month.12": string;

  // Bond titles
  "bond.title.1": string;
  "bond.title.2": string;
  "bond.title.3": string;
  "bond.title.4": string;
  "bond.title.5": string;

  // PetPage
  "pet.capsuleTitle": string;
  "pet.capsuleTitleWithNote": string; // {note}
  "pet.bubbleDismiss": string;
  "pet.snoozeRound": string;
  "pet.finishFlowTitle": string;
  "pet.finishFlowAria": string;
  "pet.extend5MinTitle": string;
  "pet.extend5MinAria": string;
  "pet.skipPhase": string;
  "pet.resetPhase": string;
  "pet.toggleTagMode": string;
  "pet.ambientOnFollowFocus": string;
  "pet.ambientOff": string;
  "pet.ambientOn": string;
  "pet.pauseMotion": string;
  "pet.resumeMotion": string;
  "pet.customAudioMissing": string;
  "pet.modeCountdownShort": string;
  "pet.modeCountdownTitle": string;
  "pet.modeStopwatch": string;
  "pet.modeStopwatchTitle": string;
  "pet.profilesLabel": string;
  "pet.manageTags": string;
  "pet.editNoteTitle": string; // {note}
  "pet.addNoteTitle": string;
  "pet.addNotePlaceholder": string;
  "pet.roundsAria": string; // {done}, {total}
  "pet.switchTagTitle": string;
  "pet.lockedTitle": string;
  "pet.rehearsalMiniBlocked": string;
  "pet.rehearsalHiddenBlocked": string;
  "pet.rehearsalUnknownScenario": string;
  "pet.openTasksTitle": string;
  "pet.openTasksAria": string;
  "pet.activeTaskTitle": string; // {title}, {done}, {est}

  // NoteFlyoutPage
  "note.title": string;
  "note.placeholder": string;
  "note.clearTitle": string;
  "note.hint": string;

  // TaskFlyoutPage
  "tasks.title": string;
  "tasks.progress": string; // {done}, {total}
  "tasks.clearCompleted": string;
  "tasks.clearCompletedTitle": string;
  "tasks.addPlaceholder": string;
  "tasks.addInputAria": string;
  "tasks.addBtn": string;
  "tasks.empty": string;
  "tasks.estDec": string;
  "tasks.estInc": string;
  "tasks.estGroupAria": string;
  "tasks.tagNone": string;
  "tasks.activeBadge": string;
  "tasks.selectTitle": string;
  "tasks.deselectTitle": string;
  "tasks.moveUp": string;
  "tasks.moveDown": string;
  "tasks.deleteAria": string; // {title}
  "tasks.toggleDoneAria": string; // {title}
  "tasks.pomoProgress": string; // {done}, {est}
  "tasks.closeAria": string;

  // SettingsPage: Header & Nav
  "settings.tabsAria": string;
  "settings.tabSettings": string;
  "settings.tabStats": string;
  "settings.winControlsAria": string;
  "settings.winMinimize": string;
  "settings.winMaximize": string;
  "settings.winClose": string;
  "settings.sidebarAria": string;
  "settings.navGeneral": string;
  "settings.navFocus": string;
  "settings.navSound": string;
  "settings.navGuard": string;
  "settings.navData": string;
  "settings.navAudio": string;
  "settings.navAppearance": string;
  "settings.navAdvanced": string;
  "settings.searchPlaceholder": string;
  "settings.searchAria": string;
  "settings.searchClearAria": string;
  "settings.searchEmpty": string; // {q}
  "settings.searchCount": string; // {count}
  "settings.stepperDecrease": string; // {label}
  "settings.stepperIncrease": string; // {label}

  // SettingsPage: Focus Rhythm
  "settings.rhythm.title": string;
  "settings.rhythm.hintActive": string;
  "settings.rhythm.hintAutoSave": string;
  "settings.rhythm.activeNotice": string;
  "settings.rhythm.modeAria": string;
  "settings.rhythm.modeCountdown": string;
  "settings.rhythm.modeStopwatch": string;
  "settings.rhythm.modeHintStopwatch": string;
  "settings.rhythm.modeHintCountdown": string;
  "settings.rhythm.presetClassic": string;
  "settings.rhythm.presetClassicSub": string;
  "settings.rhythm.presetDeep": string;
  "settings.rhythm.presetDeepSub": string;
  "settings.rhythm.presetFlow": string;
  "settings.rhythm.presetFlowSub": string;
  "settings.rhythm.focusLabel": string;
  "settings.rhythm.focusUnitStopwatch": string;
  "settings.rhythm.focusUnitCountdown": string;
  "settings.rhythm.shortBreakLabel": string;
  "settings.rhythm.shortBreakUnit": string;
  "settings.rhythm.longBreakLabel": string;
  "settings.rhythm.longBreakUnit": string;
  "settings.rhythm.roundsLabel": string;
  "settings.rhythm.roundsUnit": string;
  "settings.rhythm.dailyGoalLabel": string;
  "settings.rhythm.dailyGoalUnit": string;
  "settings.rhythm.dailyGoalDec": string;
  "settings.rhythm.dailyGoalInc": string;
  "settings.rhythm.autoBreakName": string;
  "settings.rhythm.autoBreakDesc": string;
  "settings.rhythm.autoFocusName": string;
  "settings.rhythm.autoFocusDesc": string;
  "settings.rhythm.overtimeName": string;
  "settings.rhythm.overtimeDesc": string;
  "settings.rhythm.autoPauseName": string;
  "settings.rhythm.autoPauseDesc": string;
  "settings.rhythm.countdownOnlyHint": string;
  "settings.rhythm.pauseOnLockName": string;
  "settings.rhythm.pauseOnLockDesc": string;
  "settings.rhythm.pauseOnIdleName": string;
  "settings.rhythm.pauseOnIdleDesc": string;
  "settings.rhythm.idlePauseLabel": string;
  "settings.rhythm.idlePauseUnit": string;
  "settings.focusManage.toggle": string; // {profiles}, {tags}

  // SettingsPage: Focus Profiles
  "settings.profiles.title": string;
  "settings.profiles.hint": string;
  "settings.profiles.addBtn": string;
  "settings.profiles.empty": string;
  "settings.profiles.countHint": string; // {count}
  "settings.profiles.builtin.coding": string;
  "settings.profiles.builtin.reading": string;
  "settings.profiles.builtin.flow": string;
  "settings.profiles.badgeActive": string;
  "settings.profiles.badgeCustomized": string;
  "settings.profiles.customizedHint": string;
  "settings.profiles.reapply": string;
  "settings.profiles.apply": string;
  "settings.profiles.edit": string;
  "settings.profiles.delete": string;
  "settings.profiles.deleteConfirm": string;
  "settings.profiles.nameLabel": string;
  "settings.profiles.namePlaceholder": string;
  "settings.profiles.fillCurrent": string;
  "settings.profiles.timerMode": string;
  "settings.profiles.tagLabel": string;
  "settings.profiles.tagNone": string;
  "settings.profiles.ambientLabel": string;
  "settings.profiles.tickingLabel": string;
  "settings.profiles.guardLabel": string;
  "settings.profiles.saveBtn": string;
  "settings.profiles.cancelBtn": string;
  "settings.profiles.chipAmbientOn": string;
  "settings.profiles.chipAmbientOff": string;
  "settings.profiles.chipGuardOn": string;
  "settings.profiles.chipGuardOff": string;
  "settings.profiles.metaFlow": string;

  // SettingsPage: Tags
  "settings.tags.title": string;
  "settings.tags.countHint": string; // {count}
  "settings.tags.empty": string;
  "settings.tags.removeAria": string; // {tag}
  "settings.tags.removeTitle": string;
  "settings.tags.placeholder": string;
  "settings.tags.inputAria": string;
  "settings.tags.addBtn": string;

  // SettingsPage: Break Guide
  "settings.breakGuide.title": string;
  "settings.breakGuide.statusOff": string;
  "settings.breakGuide.statusCard": string;
  "settings.breakGuide.statusMask": string;
  "settings.breakGuide.previewBtn": string;
  "settings.breakGuide.modeAria": string;
  "settings.breakGuide.modeOff": string;
  "settings.breakGuide.modeCard": string;
  "settings.breakGuide.modeMask": string;
  "settings.breakGuide.modeHintOff": string;
  "settings.breakGuide.modeHintCard": string;
  "settings.breakGuide.modeHintMask": string;
  "settings.breakGuide.kindAria": string;
  "settings.breakGuide.kindBreathing": string;
  "settings.breakGuide.kindBreathingSub": string;
  "settings.breakGuide.kindEyeRest": string;
  "settings.breakGuide.kindEyeRestSub": string;

  // BreakGuidePage
  "breakGuide.badge.card": string;
  "breakGuide.badge.mask": string;
  "breakGuide.badge.preview": string;
  "breakGuide.kind.breathing": string;
  "breakGuide.kind.eyeRest": string;
  "breakGuide.phase.inhale": string;
  "breakGuide.phase.hold": string;
  "breakGuide.phase.exhale": string;
  "breakGuide.phase.lookAway": string;
  "breakGuide.phase.done": string;
  "breakGuide.cycle": string; // {current}, {total}
  "breakGuide.copy.inhale": string;
  "breakGuide.copy.hold": string;
  "breakGuide.copy.exhale": string;
  "breakGuide.copy.lookAway": string;
  "breakGuide.copy.doneBreathing": string;
  "breakGuide.copy.doneEyeRest": string;
  "breakGuide.skip": string;
  "breakGuide.snooze": string;
  "breakGuide.closePreview": string;
  "breakGuide.done": string;
  "breakGuide.breakRemaining": string;

  // SettingsPage: Sound
  "settings.sound.title": string;
  "settings.sound.statusOn": string;
  "settings.sound.statusMuted": string;
  "settings.sound.enableName": string;
  "settings.sound.enableDesc": string;
  "settings.sound.volumeName": string;
  "settings.sound.volumeDescOn": string;
  "settings.sound.volumeDescOff": string;
  "settings.sound.previewBtn": string;
  "settings.sound.fadeInName": string;
  "settings.sound.fadeInDesc": string;
  "settings.sound.fadeInDescOff": string;
  "settings.sound.fadeInDurationName": string;
  "settings.sound.fadeInDurationDesc": string;
  "settings.sound.fadeInDurationValue": string; // {sec}

  // SettingsPage: Ambient
  "settings.ambient.title": string;
  "settings.ambient.statusOff": string;
  "settings.ambient.statusFollowFocus": string;
  "settings.ambient.statusPlaying": string;
  "settings.ambient.enableName": string;
  "settings.ambient.enableDesc": string;
  "settings.ambient.followFocusName": string;
  "settings.ambient.followFocusDesc": string;
  "settings.ambient.masterName": string;
  "settings.ambient.masterDesc": string;
  "settings.ambient.masterAria": string;
  "settings.ambient.customTracksToggle": string;
  "settings.ambient.extrasToggle": string;
  "settings.ambient.quickHint": string;
  "settings.ambient.muteTrack": string; // {label}
  "settings.ambient.unmuteTrack": string; // {label}
  "settings.ambient.trackVolumeAria": string; // {label}
  "settings.ambient.tickingName": string;
  "settings.ambient.tickingDesc": string;
  "settings.ambient.tickingVolumeName": string;
  "settings.ambient.tickingVolumeDesc": string;
  "settings.ambient.tickingVolumeAria": string;
  "settings.ambient.customTrackName": string;
  "settings.ambient.customTrackDesc": string;
  "settings.ambient.customTrackPick": string;
  "settings.ambient.customTrackReplace": string;
  "settings.ambient.customTrackClear": string;
  "settings.ambient.customTrackVolumeName": string;
  "settings.ambient.customTrackVolumeDesc": string;
  "settings.ambient.customTrackVolumeAria": string;
  "settings.ambient.customTrackMissing": string;
  "settings.ambient.customTrackError": string;
  "ambient.track.rain.label": string;
  "ambient.track.rain.desc": string;
  "ambient.track.fireplace.label": string;
  "ambient.track.fireplace.desc": string;
  "ambient.track.wind.label": string;
  "ambient.track.wind.desc": string;
  "ambient.track.cafe.label": string;
  "ambient.track.cafe.desc": string;
  "ambient.track.pink.label": string;
  "ambient.track.pink.desc": string;
  "ambient.preset.rainyStudy.label": string;
  "ambient.preset.rainyStudy.desc": string;
  "ambient.preset.cozyCabin.label": string;
  "ambient.preset.cozyCabin.desc": string;
  "ambient.preset.quietCafe.label": string;
  "ambient.preset.quietCafe.desc": string;

  // SettingsPage: Focus Guard
  "settings.guard.title": string;
  "settings.guard.statusOff": string;
  "settings.guard.statusSnoozed": string;
  "settings.guard.statusActive": string;
  "settings.guard.enableName": string;
  "settings.guard.enableDesc": string;
  "settings.guard.pickerHint": string;
  "settings.guard.loadingWindows": string;
  "settings.guard.refreshWindows": string;
  "settings.guard.readWindows": string;
  "settings.guard.searchPlaceholder": string;
  "settings.guard.searchAria": string;
  "settings.guard.noWindows": string;
  "settings.guard.noMatchingWindows": string;
  "settings.guard.procAdded": string;
  "settings.guard.addProcShort": string;
  "settings.guard.titleAdded": string;
  "settings.guard.addTitleShort": string;
  "settings.guard.procsLabel": string;
  "settings.guard.removeProcAria": string; // {proc}
  "settings.guard.procPlaceholder": string;
  "settings.guard.procInputAria": string;
  "settings.guard.addProcBtn": string;
  "settings.guard.keywordsLabel": string;
  "settings.guard.removeKwAria": string; // {kw}
  "settings.guard.kwPlaceholder": string;
  "settings.guard.kwInputAria": string;
  "settings.guard.addKwBtn": string;
  "settings.guard.advancedSummary": string; // {grace}, {cooldown}
  "settings.guard.graceLabel": string;
  "settings.guard.graceUnit": string;
  "settings.guard.cooldownLabel": string;
  "settings.guard.cooldownUnit": string;
  "settings.guard.soundAlertName": string;
  "settings.guard.soundAlertDescOn": string;
  "settings.guard.soundAlertDescOff": string;
  "settings.guard.quickProc.wechat": string;
  "settings.guard.quickProc.wechatLegacy": string;
  "settings.guard.quickProc.cloudmusic": string;

  // SettingsPage: Smart Auto-Hide / Silent
  "settings.autoHide.title": string;
  "settings.autoHide.statusOff": string;
  "settings.autoHide.statusStandby": string;
  "settings.autoHide.statusFullscreen": string;
  "settings.autoHide.statusProcess": string;
  "settings.autoHide.hidePetName": string;
  "settings.autoHide.hidePetDesc": string;
  "settings.autoHide.muteName": string;
  "settings.autoHide.muteDesc": string;
  "settings.autoHide.detectName": string;
  "settings.autoHide.detectDesc": string;
  "settings.autoHide.procsLabel": string;
  "settings.autoHide.pickerHint": string;
  "settings.autoHide.loadingWindows": string;
  "settings.autoHide.refreshWindows": string;
  "settings.autoHide.readWindows": string;
  "settings.autoHide.searchPlaceholder": string;
  "settings.autoHide.searchAria": string;
  "settings.autoHide.noWindows": string;
  "settings.autoHide.noMatchingWindows": string;
  "settings.autoHide.procAdded": string;
  "settings.autoHide.addProcShort": string;
  "settings.autoHide.removeProcAria": string; // {proc}
  "settings.autoHide.procPlaceholder": string;
  "settings.autoHide.procInputAria": string;
  "settings.autoHide.addProcBtn": string;
  "settings.autoHide.quickProc.wemeet": string;
  "settings.autoHide.quickProc.zoom": string;
  "settings.autoHide.quickProc.teams": string;
  "settings.autoHide.quickProc.obs": string;
  "settings.autoHide.quickProc.dingtalk": string;
  "settings.autoHide.quickProc.feishu": string;
  "settings.autoHide.previewTitle": string;
  "settings.autoHide.previewNormal": string;
  "settings.autoHide.previewFullscreen": string;
  "settings.autoHide.previewMeeting": string;
  "settings.autoHide.previewToggleHidden": string;
  "settings.autoHide.previewState": string; // {visible}, {autoHide}, {autoMute}
  "settings.autoHide.previewOn": string;
  "settings.autoHide.previewOff": string;

  // SettingsPage: Windows Focus Assist (honest unavailable fallback)
  "settings.focusAssist.name": string;
  "settings.focusAssist.unavailableDesc": string;

  // SettingsPage: Appearance & Pet
  "settings.appearance.title": string;
  "settings.appearance.languageName": string;
  "settings.appearance.languageDesc": string;
  "settings.appearance.languageAria": string;
  "settings.appearance.themeModeName": string;
  "settings.appearance.themeModeDesc": string;
  "settings.appearance.themeModeAria": string;
  "settings.appearance.system": string;
  "settings.appearance.light": string;
  "settings.appearance.dark": string;
  "settings.appearance.petSizeName": string;
  "settings.appearance.petSizeDescMini": string; // {pct}
  "settings.appearance.petSizeDescNormal": string; // {pct}
  "settings.appearance.petSizeSliderAria": string;
  "settings.appearance.petOpacityName": string;
  "settings.appearance.petOpacityDesc": string;
  "settings.appearance.petOpacitySliderAria": string;
  "settings.appearance.themePacksName": string;
  "settings.appearance.themePacksDesc": string;
  "settings.appearance.importing": string;
  "settings.appearance.importZip": string;
  "settings.appearance.themesDir": string;
  "settings.appearance.themePickerAria": string;
  "settings.appearance.badgeActive": string;
  "settings.appearance.badgeCustom": string;
  "settings.appearance.badgeBuiltin": string;
  "settings.appearance.themeFallbackDesc": string;

  // SettingsPage: Advanced
  "settings.hotkeys.title": string;
  "settings.hotkeys.hint": string;
  "settings.hotkeys.toggleName": string;
  "settings.hotkeys.toggleDesc": string;
  "settings.hotkeys.visibilityName": string;
  "settings.hotkeys.visibilityDesc": string;
  "settings.hotkeys.clickThroughName": string;
  "settings.hotkeys.clickThroughDesc": string;
  "settings.hotkeys.defaultSuffix": string; // {val}
  "settings.hotkeys.recording": string;
  "settings.hotkeys.unset": string;
  "settings.noteSync.title": string;
  "settings.noteSync.hint": string;
  "settings.noteSync.enabledName": string;
  "settings.noteSync.enabledDesc": string;
  "settings.noteSync.dirName": string;
  "settings.noteSync.dirDesc": string;
  "settings.noteSync.dirPlaceholder": string;
  "settings.noteSync.pickDirBtn": string;
  "settings.noteSync.templateName": string;
  "settings.noteSync.templateDesc": string;
  "settings.noteSync.syncName": string;
  "settings.noteSync.syncDesc": string;
  "settings.noteSync.syncBtn": string;
  "settings.noteSync.syncing": string;
  "settings.webhook.title": string;
  "settings.webhook.hint": string;
  "settings.webhook.empty": string;
  "settings.webhook.name": string;
  "settings.webhook.url": string;
  "settings.webhook.secret": string;
  "settings.webhook.add": string;
  "settings.webhook.test": string;
  "settings.webhook.delete": string;
  "settings.webhook.deleteConfirm": string;
  "settings.webhook.eventsHint": string;
  "settings.localApi.title": string;
  "settings.localApi.hint": string;
  "settings.localApi.enabledName": string;
  "settings.localApi.enabledDesc": string;
  "settings.localApi.portName": string;
  "settings.localApi.portDesc": string;
  "settings.localApi.tokenName": string;
  "settings.localApi.tokenDesc": string;
  "settings.localApi.copyBtn": string;
  "settings.localApi.regenBtn": string;
  "settings.localApi.regenConfirm": string;
  "settings.localApi.running": string;
  "settings.localApi.stopped": string;
  "settings.media.title": string;
  "settings.media.hint": string;
  "settings.media.enabledName": string;
  "settings.media.enabledDesc": string;
  "settings.media.playOnFocus": string;
  "settings.media.pauseOnBreak": string;
  "settings.media.pauseOnTimerStop": string;
  "settings.media.resumeAfterBreak": string;
  "settings.media.status": string;
  "settings.media.statePlaying": string;
  "settings.media.statePaused": string;
  "settings.media.stateStopped": string;
  "settings.media.stateUnavailable": string;
  "settings.media.test": string;
  "settings.devIntegrations.toggle": string;
  "settings.plugin.title": string;
  "settings.plugin.hint": string;
  "settings.plugin.empty": string;
  "settings.plugin.openDir": string;
  "settings.plugin.dirDesc": string;
  "settings.plugin.statusRunning": string;
  "settings.plugin.statusStopped": string;
  "settings.plugin.statusDisabled": string;
  "settings.plugin.statusError": string;
  "settings.plugin.unsavedHint": string;
  "settings.plugin.restart": string;
  "settings.plugin.log": string;
  "settings.plugin.permissions": string;
  "settings.plugin.configure": string;
  "settings.plugin.save": string;
  "settings.backup.title": string;
  "settings.backup.hint": string;
  "settings.backup.openAtLoginName": string;
  "settings.backup.openAtLoginDesc": string;
  "settings.backup.exportName": string;
  "settings.backup.exportDesc": string;
  "settings.backup.exportBtn": string;
  "settings.backup.mergeName": string;
  "settings.backup.mergeDesc": string;
  "settings.backup.mergeBtn": string;
  "settings.devTool.title": string;
  "settings.devTool.collapse": string;
  "settings.devTool.expand": string;
  "settings.devTool.desc": string;
  "settings.danger.title": string;
  "settings.danger.hint": string;
  "settings.danger.resetPosName": string;
  "settings.danger.resetPosDesc": string;
  "settings.danger.resetPosBtn": string;
  "settings.danger.resetAllName": string;
  "settings.danger.resetAllDesc": string;
  "settings.danger.resetAllConfirm": string;
  "settings.danger.resetAllBtn": string;
  "settings.danger.replaceBackupName": string;
  "settings.danger.replaceBackupDesc": string;
  "settings.danger.replaceBackupConfirm": string;
  "settings.danger.replaceBackupBtn": string;

  // SettingsPage: Toasts
  "toast.saveFailed": string; // {err}
  "toast.ambientPresetApplied": string; // {label}
  "toast.guardProcExists": string; // {val}
  "toast.guardProcLimit": string;
  "toast.autoHideProcExists": string; // {val}
  "toast.autoHideProcLimit": string;
  "toast.guardKwExists": string; // {val}
  "toast.guardKwLimit": string;
  "toast.readWindowsFailed": string; // {err}
  "toast.presetAppliedNext": string; // {label}
  "toast.presetApplied": string; // {label}
  "toast.profileApplied": string; // {name}
  "toast.profileAppliedNext": string; // {name}
  "toast.profileSaved": string; // {name}
  "toast.profileDeleted": string; // {name}
  "toast.profileNameRequired": string;
  "toast.profileLimit": string;
  "toast.rhythmResetNext": string;
  "toast.rhythmReset": string;
  "toast.soundReset": string;
  "toast.guardReset": string;
  "toast.hotkeysReset": string;
  "toast.tagExists": string; // {tag}
  "toast.tagLimit": string;
  "toast.hotkeyCleared": string;
  "toast.hotkeyUpdated": string; // {combo}
  "toast.openThemesDirFailed": string; // {err}
  "toast.importThemeSuccess": string; // {names}
  "toast.importThemeFailed": string;
  "toast.importThemeFailedErr": string; // {err}
  "toast.noteSaved": string;
  "toast.noteCleared": string;
  "toast.noteSaveFailed": string; // {err}
  "toast.manualRangeError": string;
  "toast.manualAdded": string; // {mins}
  "toast.manualFailed": string; // {err}
  "toast.recordDeleted": string;
  "toast.deleteFailed": string; // {err}
  "toast.backupExported": string;
  "toast.backupExportFailed": string;
  "toast.backupExportFailedErr": string; // {err}
  "toast.backupRestored": string;
  "toast.backupRestoreFailed": string;
  "toast.backupRestoreFailedErr": string; // {err}
  "toast.csvExportedPath": string; // {path}
  "toast.csvExported": string;
  "toast.csvExportFailed": string;
  "toast.csvExportFailedErr": string; // {err}
  "toast.resetAllDone": string;
  "toast.customAudioSelected": string; // {name}
  "toast.customAudioCleared": string;
  "toast.customAudioFailed": string;
  "toast.customAudioFailedErr": string; // {err}
  "toast.customAudioInvalid": string;
  "toast.customAudioTooLarge": string;
  "toast.resetPosDone": string;
  "toast.resetPosFailed": string; // {err}
  "toast.scaleUpdated": string; // {pct}
  "toast.scaleFailed": string; // {err}
  "toast.dailyMdCopied": string;
  "toast.dailyMdFetchFailed": string;
  "toast.weeklyMdCopied": string; // {weekTitle}
  "toast.copyFailed": string;
  "toast.weeklyFetchFailed": string;

  // Stats Page
  "stats.bond.totalSub": string; // {duration}, {rounds}
  "stats.bond.streakLabel": string;
  "stats.bond.checkedToday": string;
  "stats.bond.uncheckedToday": string;
  "stats.bond.dayUnit": string;
  "stats.bond.longest": string; // {days}
  "stats.bond.points": string;
  "stats.bond.maxHint": string;
  "stats.bond.nextHint": string; // {level}, {points}
  "stats.bond.milestonesAria": string;
  "stats.bond.milestone1": string;
  "stats.bond.milestone2": string;
  "stats.bond.milestone5": string;
  "stats.bond.milestoneUnlocked": string; // {lv}, {label}
  "stats.bond.milestoneLocked": string; // {lv}, {label}

  "stats.achievements.title": string;
  "stats.achievements.count": string; // {unlocked}, {total}
  "stats.achievements.aria": string;
  "stats.achievements.unlockedAt": string; // {date}
  "stats.achievements.progress": string; // {progress}, {target}
  "stats.achievements.first_focus.title": string;
  "stats.achievements.first_focus.desc": string;
  "stats.achievements.morning_reader.title": string;
  "stats.achievements.morning_reader.desc": string;
  "stats.achievements.night_owl.title": string;
  "stats.achievements.night_owl.desc": string;
  "stats.achievements.deep_flow.title": string;
  "stats.achievements.deep_flow.desc": string;
  "stats.achievements.streak_7.title": string;
  "stats.achievements.streak_7.desc": string;
  "stats.achievements.century_focus.title": string;
  "stats.achievements.century_focus.desc": string;

  "stats.metric.todayRounds": string;
  "stats.metric.avgPerRound": string; // {duration}
  "stats.metric.noRoundsToday": string;
  "stats.metric.todayFocusGoal": string;
  "stats.metric.goalReached": string;
  "stats.metric.goalTarget": string; // {mins}
  "stats.metric.goalRingAria": string; // {pct}
  "stats.metric.weekTotal": string;
  "stats.metric.dailyAvg": string; // {duration}

  "stats.trend.title": string;
  "stats.trend.unit": string;
  "stats.trend.empty": string;
  "stats.trend.barTooltip": string; // {date}, {duration}, {rounds}

  "stats.weekly.title": string;
  "stats.weekly.switchAria": string;
  "stats.weekly.thisWeek": string;
  "stats.weekly.lastWeek": string;
  "stats.weekly.weekOf": string; // {date}
  "stats.weekly.copyBtn": string;
  "stats.weekly.copyTitle": string;
  "stats.weekly.kpiTotal": string;
  "stats.weekly.wowNoPrev": string;
  "stats.weekly.wowFlat": string;
  "stats.weekly.wowDelta": string; // {sign}, {duration}, {pct}
  "stats.weekly.kpiRoundsAvg": string;
  "stats.weekly.roundsVal": string; // {rounds}
  "stats.weekly.avgSub": string; // {duration}
  "stats.weekly.roundsDelta": string; // {delta}
  "stats.weekly.kpiActivePeak": string;
  "stats.weekly.activeDaysVal": string; // {days}
  "stats.weekly.peakSub": string; // {weekday}, {duration}
  "stats.weekly.noFocusInWeek": string;
  "stats.weekly.tagDistTitle": string;
  "stats.weekly.notesTitle": string; // {count}
  "stats.weekly.expandAllNotes": string; // {count}
  "stats.weekly.notesEmpty": string; // {weekLabel}

  "stats.heatmap.title": string;
  "stats.heatmap.activeDays": string; // {days}
  "stats.heatmap.less": string;
  "stats.heatmap.more": string;
  "stats.heatmap.empty": string;

  "stats.rhythm.title": string;
  "stats.rhythm.rangeAria": string;
  "stats.rhythm.range30d": string;
  "stats.rhythm.range90d": string;
  "stats.rhythm.rangeAll": string;
  "stats.rhythm.tagFilterAria": string;
  "stats.rhythm.empty": string;
  "stats.rhythm.emptyFiltered": string;
  "stats.rhythm.lowSample": string;
  "stats.rhythm.goldenTitle": string;
  "stats.rhythm.peakSlotLabel": string;
  "stats.rhythm.peakHourLabel": string;
  "stats.rhythm.peakWeekdayLabel": string;
  "stats.rhythm.peakSlotValue": string; // {name}, {range}, {pct}
  "stats.rhythm.hourTitle": string;
  "stats.rhythm.hourTooltip": string; // {start}, {end}, {duration}, {sessions}
  "stats.rhythm.hourAxisAria": string;
  "stats.rhythm.slot.earlyMorning": string;
  "stats.rhythm.slot.morning": string;
  "stats.rhythm.slot.afternoon": string;
  "stats.rhythm.slot.evening": string;
  "stats.rhythm.slot.night": string;
  "stats.rhythm.slot.lateNight": string;
  "stats.rhythm.slotMeta": string; // {duration}, {pct}
  "stats.rhythm.weekdayTitle": string;
  "stats.rhythm.weekdayModeAria": string;
  "stats.rhythm.weekdayTotal": string;
  "stats.rhythm.weekdayAvg": string;
  "stats.rhythm.weekdayTooltip": string; // {duration}, {avg}, {activeDays}, {rounds}

  "stats.tags.title": string;
  "stats.tags.hint": string;
  "stats.tags.empty": string;
  "stats.tags.clearFilterTitle": string;
  "stats.tags.filterTitle": string; // {label}
  "stats.tags.rowMeta": string; // {duration}, {rounds}, {pct}

  "stats.records.title": string;
  "stats.records.collapseManual": string;
  "stats.records.addManual": string;
  "stats.records.copyDailyBtn": string;
  "stats.records.copyDailyTitle": string;
  "stats.records.syncNoteBtn": string;
  "stats.records.syncNoteTitle": string;
  "stats.records.exportingCsv": string;
  "stats.records.exportCsvBtn": string;
  "stats.records.manualEndedAt": string;
  "stats.records.manualMinutes": string;
  "stats.records.manualMode": string;
  "stats.records.manualModeCountdown": string;
  "stats.records.manualModeStopwatch": string;
  "stats.records.manualTag": string;
  "stats.records.manualNotePlaceholder": string;
  "stats.records.manualNoteLabel": string;
  "stats.records.saveManual": string;
  "stats.records.filterAria": string;
  "stats.records.filterAll": string; // {count}
  "stats.records.filterItem": string; // {label}, {count}
  "stats.records.empty": string;
  "stats.records.emptyFiltered": string;
  "stats.records.colPhase": string;
  "stats.records.colTag": string;
  "stats.records.colNote": string;
  "stats.records.colStart": string;
  "stats.records.colDuration": string;
  "stats.records.colStatus": string;
  "stats.records.colActions": string;
  "stats.records.noteInputPlaceholder": string;
  "stats.records.noteInputAria": string;
  "stats.records.editNoteTitle": string; // {note}
  "stats.records.addNoteTitle": string;
  "stats.records.addNoteBtn": string;
  "stats.records.flowDuration": string; // {duration}
  "stats.records.statusDone": string;
  "stats.records.statusIncomplete": string;
  "stats.records.deleteConfirmAria": string;
  "stats.records.deleteAria": string;

  // Markdown export templates
  "md.modeFlowTag": string;
  "md.weekly.heading": string; // {weekTitle}, {range}
  "md.weekly.total": string; // {duration}, {wow}
  "md.weekly.rounds": string; // {rounds}, {roundsDelta}, {avg}
  "md.weekly.roundsDeltaUp": string; // {delta}
  "md.weekly.roundsDeltaDown": string; // {delta}
  "md.weekly.roundsDeltaFlat": string;
  "md.weekly.activeDays": string; // {days}, {peak}
  "md.weekly.peakPart": string; // {date}, {weekday}, {duration}
  "md.weekly.streakBond": string; // {streak}, {longest}, {level}, {title}
  "md.weekly.dailyHeading": string;
  "md.weekly.dayItem": string; // {date}, {weekday}, {rounds}, {duration}
  "md.weekly.tagsHeading": string;
  "md.weekly.tagItem": string; // {name}, {duration}, {rounds}, {pct}
  "md.weekly.notesHeading": string; // {weekTitle}, {count}

  // MotionDebugPanel
  "motion.inlinePreview": string;
  "motion.grade.ok": string;
  "motion.grade.warn": string;
  "motion.grade.fail": string;
  "motion.state.idle": string;
  "motion.state.focus": string;
  "motion.state.focus-end": string;
  "motion.state.break": string;
  "motion.state.long-break": string;
  "motion.state.paused": string;
  "motion.state.celebrate": string;
  "motion.state.drag": string;
  "motion.state.poke": string;
  "motion.state.mini": string;
  "motion.scenario.full-cycle": string;
  "motion.scenario.rapid": string;
  "motion.scenario.pause-resume": string;
  "motion.scenario.poke-mid": string;
  "motion.rehearsalFailed": string; // {reason}
  "motion.rehearsalUnavailable": string;
  "motion.rehearsalAborted": string; // {reason}
  "motion.rehearsalAbortedInteraction": string;
  "motion.rehearsalAbortedManual": string;
  "motion.rehearsalDone": string; // {grade}, {minAlpha}, {blanks}
  "motion.rehearsalDoneSimple": string;
  "motion.sendingCommand": string; // {scenario}, {dissolve}, {blendMs}
  "motion.timeout": string;
  "motion.sendFailed": string; // {err}
  "motion.scanPreparing": string;
  "motion.noTransitionsToScan": string;
  "motion.switchedToClip": string; // {file}
  "motion.jsonCopied": string;
  "motion.unsampled": string;
  "motion.paramsLabel": string;
  "motion.dissolveStaggeredShort": string;
  "motion.dissolveLinearShort": string;
  "motion.probeEmptyHint": string;
  "motion.stageTitle": string;
  "motion.controlModeAria": string;
  "motion.modeState": string;
  "motion.modeClip": string;
  "motion.stageBgAria": string;
  "motion.bgChecker": string;
  "motion.bgWhite": string;
  "motion.overlaysAria": string;
  "motion.crosshairToggle": string; // {x}, {y}
  "motion.bboxToggle": string;
  "motion.onionToggle": string;
  "motion.currentClip": string;
  "motion.clipKind": string;
  "motion.clipState": string;
  "motion.fileName": string;
  "motion.fpsBase": string;
  "motion.statesSubhead": string;
  "motion.currentState": string; // {state}
  "motion.hasTransitionsAria": string;
  "motion.enterTitle": string;
  "motion.exitTitle": string;
  "motion.scenariosSubhead": string;
  "motion.scenariosHint": string;
  "motion.replaying": string; // {label}
  "motion.allClipsSubhead": string; // {count}
  "motion.selectClipAria": string;
  "motion.prevFrameTitle": string;
  "motion.prevFrameBtn": string;
  "motion.nextFrameTitle": string;
  "motion.nextFrameBtn": string;
  "motion.speedAria": string;
  "motion.scrubberAria": string;
  "motion.frameCounter": string; // {cur}, {total}
  "motion.tuningTitle": string;
  "motion.tuningHint": string;
  "motion.blendMsName": string;
  "motion.blendMsDesc": string;
  "motion.blendMsAria": string;
  "motion.dissolveName": string;
  "motion.dissolveDesc": string;
  "motion.dissolveAria": string;
  "motion.dissolveStaggered": string;
  "motion.dissolveLinear": string;
  "motion.tuningNote": string;
  "motion.diagTitle": string;
  "motion.currentScenario": string; // {label}
  "motion.scanning": string; // {progress}
  "motion.scanBtn": string;
  "motion.previewRunning": string;
  "motion.previewRunBtn": string;
  "motion.petRunBtn": string;
  "motion.petAbortBtn": string;
  "motion.copyJsonBtn": string;
  "motion.scanError": string; // {err}
  "motion.previewReportTitle": string;
  "motion.petReportTitle": string;
  "motion.alignResultsHead": string; // {count}
  "motion.alignApproxBadge": string;
  "motion.alignNoTransitions": string;
  "motion.colBoundary": string;
  "motion.colGrade": string;
  "motion.alignRowTitle": string;
  "motion.alignFailed": string;
  "motion.alignFootnote": string;

  // Platform capability hints
  "settings.platform.windowsOnlyHint": string;

  // Mock preview messages
  "mock.importTheme": string;
  "mock.exportCsv": string; // {count}
  "mock.exportBackup": string; // {count}
  "mock.importBackupReplace": string; // {count}
  "mock.importBackupMerge": string; // {count}
}
