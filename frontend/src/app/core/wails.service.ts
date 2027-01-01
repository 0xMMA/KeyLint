import { Injectable, InjectionToken, OnDestroy, inject, isDevMode } from '@angular/core';
import { Subject, Observable } from 'rxjs';
import { Events } from '@wailsio/runtime';

// Generated bindings — auto-updated by `wails3 generate bindings`
import * as SettingsService from '../../../bindings/keylint/internal/features/settings/service.js';
import * as WelcomeService from '../../../bindings/keylint/internal/features/welcome/service.js';
import * as ClipboardService from '../../../bindings/keylint/internal/features/clipboard/service.js';
import * as SimulateService from '../../../bindings/keylint/simulateservice.js';
import * as EnhanceService from '../../../bindings/keylint/internal/features/enhance/service.js';
import * as UpdaterService from '../../../bindings/keylint/internal/features/updater/service.js';
import * as LoggerService from '../../../bindings/keylint/internal/features/logger/service.js';
import * as PyramidizeService from '../../../bindings/keylint/internal/features/pyramidize/service.js';
import { Settings, KeyStatus } from '../../../bindings/keylint/internal/features/settings/models.js';
import { UpdateInfo, InstallResult } from '../../../bindings/keylint/internal/features/updater/models.js';
import type { BuildIdentity, DevBuild, DevChannel } from '../../../bindings/keylint/internal/features/updater/models.js';
import type { PyramidizeRequest, PyramidizeResult, RefineGlobalRequest, RefineGlobalResult, SpliceRequest, SpliceResult, AppPreset, SourcePreset } from '../../../bindings/keylint/internal/features/pyramidize/models.js';
import type { BedrockRegion, ClaudeCodeStatus, ModelList, ModelInfo } from '../../../bindings/keylint/internal/llm/models.js';
import type { BedrockConnection } from './bedrock';
import type { Notice as SilentFixNotice } from '../../../bindings/keylint/internal/features/silentfix/models.js';

export type { Settings, KeyStatus, UpdateInfo, InstallResult, ClaudeCodeStatus, ModelList, ModelInfo, BedrockRegion };
export type { BuildIdentity, DevBuild, DevChannel };
export type { PyramidizeRequest, PyramidizeResult, RefineGlobalRequest, RefineGlobalResult, SpliceRequest, SpliceResult, AppPreset, SourcePreset };
export type { SilentFixNotice };


/**
 * Whether the app runs in a browser under `ng serve` (development, Playwright),
 * where there is no backend and an unanswered call is normal. In the built app
 * it is a fault, and must not be papered over with made-up answers.
 */
export const BROWSER_MODE = new InjectionToken<boolean>('BROWSER_MODE', {
  providedIn: 'root',
  factory: () => isDevMode(),
});

// Default settings used when the Wails backend is unavailable (browser dev / Playwright mode).
const BROWSER_MODE_DEFAULTS: Settings = {
  active_provider: 'claude',
  models: {},
  providers: { ollama_url: '', aws_region: '', bedrock_auth: '', aws_profile: '', bedrock_routing: '' },
  shortcut_key: 'ctrl+g',
  shortcut_mode: 'double_tap',
  shortcut_fix: 'ctrl+g',
  shortcut_pyramidize: 'ctrl+shift+g',
  shortcut_double_tap_delay: 200,
  start_on_boot: false,
  theme_preference: 'dark',
  completed_setup: false,
  log_level: 'off',
  sensitive_logging: false,
  update_channel: '',
  developer_options: false,
  app_presets: [],
  pyramidize_quality_threshold: 0.65,
};

/** What a build that is not from the dev channel says about itself. */
const RELEASE_BUILD: BuildIdentity = { is_dev_build: false, kind: '', pr: 0, commit: '', tag: '' };

/**
 * The dev channel when the backend cannot be asked (browser dev / Playwright
 * mode, or a rejected RPC): an empty list with a reason, never an exception —
 * the About tab shows the reason instead of breaking.
 */
function unavailableDevChannel(): DevChannel {
  return {
    current: { ...RELEASE_BUILD },
    builds: [],
    orphaned: false,
    latest_release: '',
    latest_release_date: '',
    new_release_since_build: false,
    error: 'The dev channel is not available right now.',
  };
}

// In browser dev / Playwright mode there is no machine to inspect, so the CLI
// counts as absent and the UI falls back to the BYOK path.
const BROWSER_MODE_CLAUDE_CODE: ClaudeCodeStatus = {
  installed: false,
  path: '',
  version: '',
  loggedIn: false,
};

/**
 * Browser dev / Playwright mode has no backend to ask, and neither does a
 * rejected RPC. "unreachable" is literally true in both cases, and it is a
 * source the UI has wording for — "static" was retired and would now fall
 * through every switch to silence.
 */
function emptyModelList(): ModelList {
  return { models: [], source: 'unreachable' };
}

@Injectable({ providedIn: 'root' })
export class WailsService implements OnDestroy {
  private readonly browserMode = inject(BROWSER_MODE);
  private readonly silentFixOpen = new Subject<SilentFixNotice>();
  private readonly shortcutPyramidize = new Subject<string>();
  private readonly settingsChanged = new Subject<void>();
  private readonly unsubscribers: Array<() => void> = [];
  /**
   * A Pyramidize shortcut no page has handled yet. The shell navigates to the
   * Pyramidize page on the event, but that page subscribes only after its own
   * async setup, by which time the event has gone; it takes this instead.
   */
  private pyramidizePending = false;

  /**
   * Emits when the user clicks a silent-fix notification. The fix itself runs
   * in Go (internal/features/silentfix) with the window hidden; this is the
   * only moment the frontend takes part.
   */
  readonly silentFixOpen$: Observable<SilentFixNotice> = this.silentFixOpen.asObservable();
  /** Emits on pyramidize shortcut (open Pyramidize UI). */
  readonly shortcutPyramidize$: Observable<string> = this.shortcutPyramidize.asObservable();
  /** Emits whenever settings are saved from the backend. */
  readonly settingsChanged$: Observable<void> = this.settingsChanged.asObservable();

  constructor() {
    this.listenToEvents();
  }

  private listenToEvents(): void {
    this.unsubscribers.push(
      Events.On('silentfix:open', (ev) => {
        this.silentFixOpen.next(ev.data as SilentFixNotice);
      }),
      Events.On('shortcut:pyramidize', (ev) => {
        this.pyramidizePending = true;
        this.shortcutPyramidize.next(ev.data as string);
      }),
      Events.On('settings:changed', () => {
        this.settingsChanged.next();
      }),
    );
  }

  /**
   * Whether a Pyramidize shortcut is waiting to be handled. For the shell, which
   * brings the page up but leaves the shortcut to it.
   */
  hasPendingPyramidize(): boolean {
    return this.pyramidizePending;
  }

  /**
   * Whether a Pyramidize shortcut is waiting to be handled, and clears it: one
   * shortcut loads the clipboard once, on whichever side of the page's
   * subscription it arrived.
   */
  takePendingPyramidize(): boolean {
    const pending = this.pyramidizePending;
    this.pyramidizePending = false;
    return pending;
  }

  /**
   * The saved settings. Rejects when the app cannot read them: a caller that
   * got defaults instead could not tell, and Settings would save them over the
   * real ones (#112). Only browser mode, which has nothing to save to, gets
   * defaults.
   */
  async loadSettings(): Promise<Settings> {
    try {
      return await SettingsService.Get();
    } catch (e) {
      if (this.browserMode) return { ...BROWSER_MODE_DEFAULTS };
      throw e;
    }
  }

  saveSettings(s: Settings): Promise<void> {
    return SettingsService.Save(s);
  }

  /**
   * Switches the active provider and saves that one field, leaving anything
   * else the settings screen has pending unsaved. Rejects with the backend's
   * error, so the screen can keep its marker where it was.
   */
  setActiveProvider(provider: string): Promise<void> {
    return SettingsService.SetActiveProvider(provider);
  }

  /**
   * Turns the developer options on or off and saves that one field, leaving
   * anything else the settings screen has pending unsaved. Rejects with the
   * backend's error.
   */
  setDeveloperOptions(enabled: boolean): Promise<void> {
    return SettingsService.SetDeveloperOptions(enabled);
  }

  /**
   * Sets the update channel ('' is Auto) and saves that one field, like
   * setDeveloperOptions: the channel takes effect when it is picked. Rejects
   * with the backend's error.
   */
  setUpdateChannel(channel: string): Promise<void> {
    return SettingsService.SetUpdateChannel(channel);
  }

  isFirstRun(): Promise<boolean> {
    try {
      return WelcomeService.IsFirstRun().catch(() => false);
    } catch {
      return Promise.resolve(false);
    }
  }

  completeSetup(): Promise<void> {
    return WelcomeService.CompleteSetup();
  }

  readClipboard(): Promise<string> {
    return ClipboardService.Read();
  }

  writeClipboard(text: string): Promise<void> {
    return ClipboardService.Write(text);
  }

  pasteToForeground(): Promise<void> {
    try {
      return ClipboardService.PasteToForeground().catch(() => {});
    } catch {
      return Promise.resolve();
    }
  }

  getKeyStatus(provider: string): Promise<KeyStatus> {
    try {
      return SettingsService.GetKeyStatus(provider).catch(() => ({ is_set: false, source: 'none' }));
    } catch {
      return Promise.resolve({ is_set: false, source: 'none' });
    }
  }

  getKey(provider: string): Promise<string> {
    try {
      // Do NOT swallow async errors here — let Wails RPC failures surface as real errors
      // so "key not configured" is not confused with "key retrieval failed".
      // Only the synchronous catch handles browser mode (Wails runtime unavailable).
      return SettingsService.GetKey(provider);
    } catch {
      return Promise.resolve(''); // Browser/Playwright mode: Wails runtime not initialised
    }
  }

  /**
   * Stores a key in the OS keyring. Rejects with the backend's error — a
   * keyring that refused the key must not look like a key that was saved.
   * Only browser mode (no Wails runtime) resolves without doing anything.
   */
  setKey(provider: string, key: string): Promise<void> {
    try {
      return SettingsService.SetKey(provider, key);
    } catch {
      return Promise.resolve();
    }
  }

  deleteKey(provider: string): Promise<void> {
    try {
      return SettingsService.DeleteKey(provider).catch(() => {});
    } catch {
      return Promise.resolve();
    }
  }

  /**
   * Lists the models a provider can serve. Never rejects: the source on the
   * returned list says what happened — see internal/llm/models.go and
   * core/model-source.ts for the wording each case gets.
   */
  listModels(provider: string): Promise<ModelList> {
    try {
      return SettingsService.ListModels(provider).catch(() => emptyModelList());
    } catch {
      return Promise.resolve(emptyModelList());
    }
  }

  /** listModels, but past the backend's cache: the provider is asked again. */
  refreshModels(provider: string): Promise<ModelList> {
    try {
      return SettingsService.RefreshModels(provider).catch(() => emptyModelList());
    } catch {
      return Promise.resolve(emptyModelList());
    }
  }

  /**
   * Saves the AWS Bedrock connection (region, sign-in, routing) and nothing
   * else. Rejects with the backend's error, so the card can keep what was
   * saved before.
   */
  setBedrock(connection: BedrockConnection): Promise<void> {
    return SettingsService.SetBedrock(connection);
  }

  /** The regions the AWS Bedrock card offers, from the build. No network call. */
  getBedrockRegions(): Promise<BedrockRegion[]> {
    try {
      return SettingsService.BedrockRegions().catch(() => []);
    } catch {
      return Promise.resolve([]);
    }
  }

  /**
   * The AWS Bedrock card's Test connection: one tiny call with the saved
   * connection. Resolves with the model ID it reached; rejects with the error
   * a fix would show. Only ever on the user's click.
   */
  testBedrock(): Promise<string> {
    return SettingsService.TestBedrock();
  }

  /**
   * Reports whether the Claude Code CLI is installed on this machine and signed
   * in. The backend only looks — signing in happens in the user's own terminal.
   *
   * The answer is cached for a minute on the Go side, because the probe spawns
   * processes and four screens ask for it. Pass force from a re-check button:
   * a user pressing one has just done something they expect to be noticed.
   */
  getClaudeCodeStatus(force = false): Promise<ClaudeCodeStatus> {
    try {
      return SettingsService.GetClaudeCodeStatus(force).catch(() => ({ ...BROWSER_MODE_CLAUDE_CODE }));
    } catch {
      return Promise.resolve({ ...BROWSER_MODE_CLAUDE_CODE });
    }
  }

  resetSettings(): Promise<void> {
    try {
      return SettingsService.ResetToDefaults().catch(() => {});
    } catch {
      return Promise.resolve();
    }
  }

  enhance(text: string): Promise<string> {
    // API call made from Go — avoids WebKit WebView network-policy issues on Linux.
    return EnhanceService.Enhance(text);
  }

  getVersion(): Promise<string> {
    try {
      return UpdaterService.GetVersion().catch(() => 'dev');
    } catch {
      return Promise.resolve('dev');
    }
  }

  checkForUpdate(): Promise<UpdateInfo> {
    return UpdaterService.CheckForUpdate();
  }

  downloadAndInstall(): Promise<InstallResult> {
    return UpdaterService.DownloadAndInstall();
  }

  /**
   * The way back from a beta: installs the newest stable release over the
   * newer pre-release, when the last check offered it (`return_version`).
   */
  returnToRelease(): Promise<InstallResult> {
    return UpdaterService.ReturnToRelease();
  }

  setShortcutPaused(paused: boolean): Promise<void> {
    try {
      return SimulateService.SetShortcutPaused(paused).catch(() => {});
    } catch {
      return Promise.resolve();
    }
  }

  /** Whether this is a dev-channel build, and which. No network call. */
  getBuildIdentity(): Promise<BuildIdentity> {
    try {
      return UpdaterService.GetBuildIdentity().catch(() => ({ ...RELEASE_BUILD }));
    } catch {
      return Promise.resolve({ ...RELEASE_BUILD });
    }
  }

  /**
   * The dev channel's builds and the running build's place among them. Never
   * rejects: GitHub being unreachable or rate-limited arrives in `error`.
   * force skips the backend's one-minute cache (a Refresh button).
   */
  listDevBuilds(force = false): Promise<DevChannel> {
    try {
      return UpdaterService.ListDevBuilds(force).catch(() => unavailableDevChannel());
    } catch {
      return Promise.resolve(unavailableDevChannel());
    }
  }

  installDevBuild(tag: string): Promise<InstallResult> {
    return UpdaterService.InstallDevBuild(tag);
  }

  /** The way back from a dev build: the newest real release on the update channel. */
  installLatestRelease(): Promise<InstallResult> {
    return UpdaterService.InstallLatestRelease();
  }

  simulateShortcut(): Promise<void> {
    if (!isDevMode()) return Promise.resolve();
    return SimulateService.SimulateShortcut();
  }

  log(level: string, msg: string): Promise<void> {
    try {
      return LoggerService.Log(level, msg).catch(() => {});
    } catch {
      return Promise.resolve();
    }
  }

  // ── Pyramidize RPCs ────────────────────────────────────────────────────────

  pyramidize(req: PyramidizeRequest): Promise<PyramidizeResult> {
    return PyramidizeService.Pyramidize(req);
  }

  refineGlobal(req: RefineGlobalRequest): Promise<RefineGlobalResult> {
    return PyramidizeService.RefineGlobal(req);
  }

  splice(req: SpliceRequest): Promise<SpliceResult> {
    return PyramidizeService.Splice(req);
  }

  cancelOperation(): Promise<void> {
    try {
      return PyramidizeService.CancelOperation().catch(() => {});
    } catch {
      return Promise.resolve();
    }
  }

  sendBack(text: string, html: string): Promise<void> {
    return PyramidizeService.SendBack(text, html);
  }

  getSourceApp(): Promise<string> {
    try {
      return PyramidizeService.GetSourceApp().catch(() => '');
    } catch {
      return Promise.resolve('');
    }
  }

  getAppPresets(): Promise<AppPreset[]> {
    try {
      return PyramidizeService.GetAppPresets().catch(() => []);
    } catch {
      return Promise.resolve([]);
    }
  }

  /**
   * What the choice page shows for a captured window title: the form to
   * preselect (its app preset, else email), whether that is a remembered
   * preset, and the name "Remember <form> for <app>" stores one under — ''
   * when nothing safe can be remembered for that title.
   */
  getSourcePreset(title: string): Promise<SourcePreset> {
    const none: SourcePreset = { app: '', documentType: 'email', remembered: false };
    try {
      return PyramidizeService.GetSourcePreset(title).catch(() => none);
    } catch {
      return Promise.resolve(none);
    }
  }

  setAppPreset(preset: AppPreset): Promise<void> {
    return PyramidizeService.SetAppPreset(preset);
  }

  deleteAppPreset(sourceApp: string): Promise<void> {
    return PyramidizeService.DeleteAppPreset(sourceApp);
  }

  ngOnDestroy(): void {
    this.unsubscribers.forEach(fn => fn());
    this.silentFixOpen.complete();
    this.shortcutPyramidize.complete();
    this.settingsChanged.complete();
  }
}
