import { describe, it, expect, beforeEach, vi, afterEach } from 'vitest';
import { ChangeDetectorRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ComponentFixture } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { ActivatedRoute, convertToParamMap } from '@angular/router';
import { SettingsComponent } from './settings.component';
import { SettingsAboutComponent } from './settings-about/settings-about.component';
import { AppPresetsComponent } from './app-presets/app-presets.component';
import { WailsService, ClaudeCodeStatus, KeyStatus } from '../../core/wails.service';
import { createWailsMock, defaultSettings, defaultKeyStatus, defaultUpdateInfo, defaultClaudeCodeStatus, defaultModelList, bedrockModelList } from '../../../testing/wails-mock';

type AppSettingsProviders = typeof defaultSettings.providers;

function makeActivatedRoute(tab?: string): Partial<ActivatedRoute> {
  return {
    snapshot: {
      queryParamMap: convertToParamMap(tab ? { tab } : {}),
    } as ActivatedRoute['snapshot'],
  };
}

// kl-select's options open in the CDK overlay container on <body>, outside
// the fixture; spec files share one document, so it is emptied after each test.
afterEach(() => {
  document.querySelector('.cdk-overlay-container')?.replaceChildren();
});

/** The About tab's component, which owns the update check and the developer options. */
function aboutOf(fixture: ComponentFixture<SettingsComponent>): SettingsAboutComponent {
  return fixture.debugElement.query(By.directive(SettingsAboutComponent)).componentInstance;
}

describe('SettingsComponent', () => {
  let fixture: ComponentFixture<SettingsComponent>;
  let component: SettingsComponent;
  let el: HTMLElement;
  let wailsMock: ReturnType<typeof createWailsMock>;

  beforeEach(async () => {
    wailsMock = createWailsMock();
    wailsMock.loadSettings.mockResolvedValue({ ...defaultSettings });
    wailsMock.getKeyStatus.mockResolvedValue({ ...defaultKeyStatus });

    await TestBed.configureTestingModule({
      imports: [SettingsComponent],
      providers: [
        { provide: WailsService, useValue: wailsMock },
        { provide: ActivatedRoute, useValue: makeActivatedRoute() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(SettingsComponent);
    component = fixture.componentInstance;
    el = fixture.nativeElement;

    // Pre-initialize to avoid @if(settings) NG0100 from async ngOnInit
    component.settings = { ...defaultSettings };

    fixture.detectChanges();
    await fixture.whenStable();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  // --- DOM tests ---

  it('renders tab list after settings load', () => {
    expect(el.querySelector('[role="tablist"]')).toBeTruthy();
    expect(Array.from(el.querySelectorAll('[role="tab"]')).map(t => t.textContent?.trim()))
      .toEqual(['General', 'AI providers', 'App defaults', 'About']);
  });

  it('log-level section contains select and hint text', () => {
    const section = el.querySelector('[data-testid="log-level-section"]');
    expect(section).toBeTruthy();
    expect(section!.querySelector('kl-select')).toBeTruthy();
    expect(section!.querySelector('small')).toBeTruthy();
  });

  it('sensitive-logging section contains both toggle and hint text', () => {
    const section = el.querySelector('[data-testid="sensitive-logging-section"]');
    expect(section).toBeTruthy();
    expect(section!.querySelector('kl-switch [role="switch"]')).toBeTruthy();
    expect(section!.querySelector('small')).toBeTruthy();
  });

  it('renders shortcut mode toggle in general tab', () => {
    expect(el.querySelector('[data-testid="shortcut-mode-section"]')).toBeTruthy();
    expect(el.querySelector('[data-testid="shortcut-fix-section"]')).toBeTruthy();
  });

  it('Save button is present', () => {
    expect(el.querySelector('[data-testid="save-btn"]')).toBeTruthy();
  });

  it('Reset to Defaults button is present', () => {
    expect(el.querySelector('[data-testid="reset-btn"]')).toBeTruthy();
  });

  it('saved banner appears in DOM after save', async () => {
    vi.useFakeTimers();
    void component.save();
    await Promise.resolve();
    fixture.detectChanges();
    expect(el.querySelector('[data-testid="saved-banner"]')).toBeTruthy();
  });

  // --- Logic tests ---

  it('creates successfully', () => {
    expect(component).toBeTruthy();
  });

  it('loads settings on init', async () => {
    await component.ngOnInit();
    expect(wailsMock.loadSettings).toHaveBeenCalled();
    expect(component.settings).toMatchObject({ active_provider: 'openai' });
  });

  it('ngOnInit loads key statuses for all providers', async () => {
    await component.ngOnInit();
    expect(wailsMock.getKeyStatus).toHaveBeenCalledWith('openai');
    expect(wailsMock.getKeyStatus).toHaveBeenCalledWith('claude');
  });

  it('save() calls saveSettings with current settings', async () => {
    await component.save();
    expect(wailsMock.saveSettings).toHaveBeenCalledWith(
      expect.objectContaining({ active_provider: 'openai' }),
    );
  });

  it('save() shows saved banner', async () => {
    vi.useFakeTimers();
    void component.save();
    await Promise.resolve();
    expect(component.saved).toBe(true);
  });

  it('save() hides saved banner after 3 seconds', async () => {
    vi.useFakeTimers();
    void component.save();
    await Promise.resolve();
    vi.advanceTimersByTime(3000);
    expect(component.saved).toBe(false);
  });

  it('save sends log_level to backend', async () => {
    component.settings!.log_level = 'warning';
    await component.save();
    expect(wailsMock.saveSettings).toHaveBeenCalledWith(
      expect.objectContaining({ log_level: 'warning' }),
    );
  });

  it('save() does nothing when settings is null', async () => {
    component.settings = null;
    await component.save();
    expect(wailsMock.saveSettings).not.toHaveBeenCalled();
  });

  it('resetToDefaults() calls resetSettings and reloads settings', async () => {
    await component.resetToDefaults();
    expect(wailsMock.resetSettings).toHaveBeenCalled();
    expect(wailsMock.loadSettings).toHaveBeenCalled();
  });

  it('saveKey() calls wails.setKey and refreshes status', async () => {
    wailsMock.setKey.mockResolvedValue(undefined);
    wailsMock.getKeyStatus.mockResolvedValue({ is_set: true, source: 'keyring' });

    const pk = component.providerKeys[0]; // openai
    pk.draftKey = 'sk-test';
    await component.saveKey(pk);

    expect(wailsMock.setKey).toHaveBeenCalledWith('openai', 'sk-test');
    expect(pk.status?.is_set).toBe(true);
    expect(pk.editing).toBe(false);
  });

  it('clearKey() calls wails.deleteKey and refreshes status', async () => {
    wailsMock.deleteKey.mockResolvedValue(undefined);
    wailsMock.getKeyStatus.mockResolvedValue({ is_set: false, source: 'none' });

    const pk = component.providerKeys[0];
    await component.clearKey(pk);

    expect(wailsMock.deleteKey).toHaveBeenCalledWith('openai');
    expect(pk.status?.is_set).toBe(false);
  });

  describe('activeTab from query param', () => {
    it('defaults to "general" when no tab param is present', async () => {
      // Outer beforeEach provides makeActivatedRoute() with no tab param
      await component.ngOnInit();
      expect(component.activeTab).toBe('general');
    });

    it('sets activeTab to "about" when tab=about query param is present', async () => {
      const route = TestBed.inject(ActivatedRoute);
      vi.spyOn(route.snapshot.queryParamMap, 'get').mockReturnValue('about');
      await component.ngOnInit();
      expect(component.activeTab).toBe('about');
    });
  });

  describe('About tab', () => {
    // Same wording as the sidebar (#21): one "v", and "dev" stays "dev".
    describe('version label', () => {
      for (const [raw, shown] of [
        ['v3.6.0', 'Version: v3.6.0'], ['3.6.0', 'Version: v3.6.0'], ['dev', 'Version: dev'],
        // Dev-channel builds are named by what they were built from.
        ['0.0.0-pr.12+abc1234def', 'Version: PR #12 · abc1234'], ['0.0.0-main+deadbee', 'Version: main · deadbee'],
      ] as const) {
        it(`shows "${raw}" as "${shown}"`, async () => {
          TestBed.resetTestingModule();
          const wailsMock = createWailsMock();
          wailsMock.getVersion.mockResolvedValue(raw);
          await TestBed.configureTestingModule({
            imports: [SettingsComponent],
            providers: [
              { provide: WailsService, useValue: wailsMock },
              { provide: ActivatedRoute, useValue: makeActivatedRoute('about') },
            ],
          }).compileComponents();
          const fixture = TestBed.createComponent(SettingsComponent);
          fixture.componentInstance.settings = { ...defaultSettings };
          fixture.detectChanges();
          await fixture.whenStable();
          await fixture.whenStable();
          fixture.detectChanges();

          const text = fixture.nativeElement.querySelector('[data-testid="app-version"]')?.textContent?.trim();
          expect(text).toBe(shown);
        });
      }
    });

    it('displays app version after init', async () => {
      wailsMock.getVersion.mockResolvedValue('3.6.0');
      await component.ngOnInit();
      fixture.detectChanges();
      expect(component.appVersion).toBe('3.6.0');
    });

    it('checkForUpdate() sets updateInfo when update is available', async () => {
      wailsMock.checkForUpdate.mockResolvedValue({
        ...defaultUpdateInfo,
        is_available: true,
        latest_version: '3.7.0',
        notes: 'Bug fixes',
      });
      const about = aboutOf(fixture);
      await about.checkForUpdate();
      expect(about.updateInfo?.is_available).toBe(true);
      expect(about.updateInfo?.latest_version).toBe('3.7.0');
      expect(about.updateError).toBe('');
    });

    it('checkForUpdate() sets updateError when check throws', async () => {
      wailsMock.checkForUpdate.mockRejectedValue(new Error('network error'));
      const about = aboutOf(fixture);
      await about.checkForUpdate();
      expect(about.updateError).toContain('network error');
      expect(about.updateInfo).toBeNull();
    });

    it('update channel selector renders in About tab', async () => {
      // Click on the About tab to activate it.
      const aboutTab = el.querySelector('[role="tab"][data-value="about"]') as HTMLElement;
      aboutTab.click();
      fixture.detectChanges();
      await fixture.whenStable();
      fixture.detectChanges();

      const section = el.querySelector('[data-testid="update-channel-section"]');
      expect(section).toBeTruthy();
      expect(section!.querySelector('kl-select')).toBeTruthy();
      expect(el.querySelector('[role="tabpanel"][data-active="true"]')!.contains(section)).toBe(true);
    });

    it('installUpdate() sets updateSuccess on success', async () => {
      wailsMock.downloadAndInstall.mockResolvedValue({ restart_required: false });
      const about = aboutOf(fixture);
      about.updateInfo = { ...defaultUpdateInfo, is_available: true, latest_version: '3.7.0' };
      await about.installUpdate();
      expect(about.updateSuccess).toBe(true);
      expect(wailsMock.downloadAndInstall).toHaveBeenCalled();
    });

    it('installUpdate() shows restart message when restart_required is true', async () => {
      wailsMock.downloadAndInstall.mockResolvedValue({ restart_required: true });
      const about = aboutOf(fixture);
      about.updateInfo = { ...defaultUpdateInfo, is_available: true, latest_version: '3.7.0' };
      await about.installUpdate();
      expect(about.updateSuccess).toBe(true);
      expect(about.updateRestartRequired).toBe(true);
    });

    describe('developer options', () => {
      // Renders Settings on the About tab with the given settings and build.
      async function renderAbout(opts: { developerOptions?: boolean; devBuild?: boolean } = {}) {
        TestBed.resetTestingModule();
        const mock = createWailsMock();
        mock.loadSettings.mockResolvedValue({ ...defaultSettings, developer_options: !!opts.developerOptions });
        if (opts.devBuild) {
          mock.getVersion.mockResolvedValue('0.0.0-pr.12+abc1234');
          mock.getBuildIdentity.mockResolvedValue({ is_dev_build: true, kind: 'pr', pr: 12, commit: 'abc1234', tag: 'v0.0.0-pr.12' });
        }
        await TestBed.configureTestingModule({
          imports: [SettingsComponent],
          providers: [
            { provide: WailsService, useValue: mock },
            { provide: ActivatedRoute, useValue: makeActivatedRoute('about') },
          ],
        }).compileComponents();
        const f = TestBed.createComponent(SettingsComponent);
        f.componentInstance.settings = { ...defaultSettings, developer_options: !!opts.developerOptions };
        f.detectChanges();
        await f.whenStable();
        await f.whenStable();
        f.detectChanges();
        const root: HTMLElement = f.nativeElement;
        const tap = async (times: number) => {
          for (let i = 0; i < times; i++) {
            (root.querySelector('[data-testid="version-tap"]') as HTMLButtonElement).click();
            await f.whenStable();
          }
          f.detectChanges();
          await f.whenStable();
          f.detectChanges();
        };
        return { f, root, mock, tap, q: (id: string) => root.querySelector(`[data-testid="${id}"]`) };
      }

      it('are hidden by default: no toggle, no dev channel', async () => {
        const { q } = await renderAbout();
        expect(q('developer-options-section')).toBeNull();
        expect(q('dev-channel')).toBeNull();
        expect(q('update-channel-section')).toBeTruthy();
      });

      it('count down from the third tap and unlock on the seventh, saving at once', async () => {
        const { q, tap, mock } = await renderAbout();

        await tap(2);
        expect(q('unlock-hint')?.textContent?.trim()).toBe('');
        await tap(4);
        expect(q('unlock-hint')?.textContent?.trim()).toBe('1 more tap to turn on the developer options.');
        expect(mock.setDeveloperOptions).not.toHaveBeenCalled();
        expect(q('dev-channel')).toBeNull();

        await tap(1);
        expect(mock.setDeveloperOptions).toHaveBeenCalledExactlyOnceWith(true);
        expect(mock.saveSettings).not.toHaveBeenCalled();
        expect(q('unlock-hint')?.textContent?.trim()).toBe('Developer options are on.');
        expect(q('developer-options-section')).toBeTruthy();
        expect(q('dev-channel')).toBeTruthy();
      });

      it('stay locked when the save fails, and say so', async () => {
        const { q, tap, mock } = await renderAbout();
        mock.setDeveloperOptions.mockRejectedValue(new Error('disk full'));
        await tap(7);
        expect(q('developer-options-error')?.textContent).toContain('disk full');
        expect(q('dev-channel')).toBeNull();
      });

      it('switch off again and hide the dev channel', async () => {
        const { f, q, mock } = await renderAbout({ developerOptions: true });
        expect(q('dev-channel')).toBeTruthy();

        (q('developer-options-toggle')?.querySelector('[role="switch"]') as HTMLButtonElement).click();
        await f.whenStable();
        f.detectChanges();

        expect(mock.setDeveloperOptions).toHaveBeenCalledExactlyOnceWith(false);
        expect(q('developer-options-section')).toBeNull();
        expect(q('dev-channel')).toBeNull();
      });

      it('keep the switch on when turning them off fails', async () => {
        const { f, q, mock } = await renderAbout({ developerOptions: true });
        mock.setDeveloperOptions.mockRejectedValue(new Error('disk full'));

        (q('developer-options-toggle')?.querySelector('[role="switch"]') as HTMLButtonElement).click();
        await f.whenStable();
        f.detectChanges();
        await f.whenStable();
        f.detectChanges();

        // NgModel writes a re-created control's value one microtask late.
        await f.whenStable();
        f.detectChanges();
        expect(q('developer-options-error')?.textContent).toContain('disk full');
        expect(q('dev-channel')).toBeTruthy();
        // What the switch draws, not only what is saved.
        expect(q('developer-options-toggle')?.querySelector('[role="switch"]')?.getAttribute('aria-checked')).toBe('true');
      });

      it('replace the normal update check with the dev channel in a dev build, even when off', async () => {
        const { q, mock } = await renderAbout({ devBuild: true });
        expect(q('check-update-btn')).toBeNull();
        // Still settable: it picks the release the "latest release" offer installs.
        expect(q('update-channel-section')).toBeTruthy();
        expect(q('dev-channel')).toBeTruthy();
        expect(mock.listDevBuilds).toHaveBeenCalled();
      });
    });

    describe('update channel and the way back from a beta', () => {
      // Michael, 2026-12-19: on v5.0.2-beta1 he picked Stable and checked for
      // updates. The app said "You are already on the latest version." and
      // offered no way back to v5.0.1 — and the check asked about the channel
      // saved before, not the one on screen, until the page was saved.
      async function renderAbout(channel: string, opts: { developerOptions?: boolean } = {}) {
        TestBed.resetTestingModule();
        const mock = createWailsMock();
        const start = { ...defaultSettings, update_channel: channel, developer_options: !!opts.developerOptions };
        mock.loadSettings.mockResolvedValue({ ...start });
        mock.getVersion.mockResolvedValue('5.0.2-beta1');
        await TestBed.configureTestingModule({
          imports: [SettingsComponent],
          providers: [
            { provide: WailsService, useValue: mock },
            { provide: ActivatedRoute, useValue: makeActivatedRoute('about') },
          ],
        }).compileComponents();
        const f = TestBed.createComponent(SettingsComponent);
        f.componentInstance.settings = { ...start };
        f.detectChanges();
        await f.whenStable();
        await f.whenStable();
        f.detectChanges();
        const root: HTMLElement = f.nativeElement;
        const settle = async () => {
          await f.whenStable();
          f.detectChanges();
          await f.whenStable();
          f.detectChanges();
        };
        const q = (id: string) => root.querySelector<HTMLElement>(`[data-testid="${id}"]`);
        const select = () => q('update-channel-section')!.querySelector<HTMLElement>('kl-select button')!;
        const pickChannel = async (label: string) => {
          select().click();
          f.detectChanges();
          const option = Array.from(document.querySelectorAll<HTMLElement>('.cdk-overlay-container [role="option"]'))
            .find(o => o.textContent?.replace(/\s+/g, ' ').trim() === label);
          expect(option, `option "${label}"`).toBeTruthy();
          option!.click();
          await settle();
        };
        const press = async (id: string) => {
          q(id)!.querySelector('button')!.click();
          await settle();
        };
        return { mock, q, select, pickChannel, press, settle };
      }

      const onBeta = { ...defaultUpdateInfo, current_version: '5.0.2-beta1', latest_version: '5.0.1', channel: 'stable', return_version: '5.0.1' };

      it('saves the channel the moment it is picked, without the page Save', async () => {
        const { mock, pickChannel } = await renderAbout('pre-release');
        await pickChannel('Stable');
        expect(mock.setUpdateChannel).toHaveBeenCalledExactlyOnceWith('stable');
        expect(mock.saveSettings).not.toHaveBeenCalled();
      });

      it('on a beta with Stable, offers the way back instead of "already on the latest version"', async () => {
        const { mock, q, press } = await renderAbout('stable');
        mock.checkForUpdate.mockResolvedValue(onBeta);

        await press('check-update-btn');
        expect(q('update-error-msg')).toBeNull();
        const msg = q('update-return-msg')?.textContent ?? '';
        expect(msg).toContain('v5.0.2-beta1');
        expect(msg).toContain('v5.0.1');
        expect(q('return-to-release-btn')?.textContent).toContain('Back to v5.0.1');

        await press('return-to-release-btn');
        expect(mock.returnToRelease).toHaveBeenCalledTimes(1);
        expect(mock.downloadAndInstall).not.toHaveBeenCalled();
        expect(q('update-success-msg')).toBeTruthy();
        expect(q('update-return-msg')).toBeNull();
      });

      it('shows a failed way back as an error, not as news', async () => {
        const { mock, q, press } = await renderAbout('stable');
        mock.checkForUpdate.mockResolvedValue(onBeta);
        mock.returnToRelease.mockRejectedValue(new Error('download failed'));

        await press('check-update-btn');
        await press('return-to-release-btn');
        const err = q('update-error-msg');
        expect(err?.textContent).toContain('download failed');
        expect(err?.getAttribute('data-severity')).toBe('error');
      });

      it('a new pick clears the last check, which answered for the old channel', async () => {
        const { q, press, pickChannel } = await renderAbout('pre-release');
        await press('check-update-btn');
        expect(q('update-error-msg')?.textContent).toContain('already on the latest version');

        await pickChannel('Stable');
        expect(q('update-error-msg')).toBeNull();
      });

      it('puts the select back when the save fails, and says so', async () => {
        const { mock, q, select, pickChannel, settle } = await renderAbout('pre-release');
        mock.setUpdateChannel.mockRejectedValue(new Error('disk full'));

        await pickChannel('Stable');
        // NgModel writes a control's value one microtask late.
        await settle();
        expect(q('update-channel-error')?.textContent).toContain('disk full');
        expect(select().textContent).toContain('Pre-release');
      });

      // Review of #150 from here on.
      it('reloads the dev channel after a pick, so its way back names the new channel\'s release', async () => {
        const { mock, pickChannel } = await renderAbout('', { developerOptions: true });
        const before = mock.listDevBuilds.mock.calls.length;
        expect(before).toBeGreaterThan(0);

        await pickChannel('Stable');
        expect(mock.listDevBuilds.mock.calls.length).toBe(before + 1);
        expect(mock.listDevBuilds).toHaveBeenLastCalledWith(false);
      });

      it('a later page Save keeps the picked channel', async () => {
        const { mock, pickChannel, press } = await renderAbout('pre-release');
        await pickChannel('Stable');
        await press('save-btn');
        expect(mock.saveSettings).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ update_channel: 'stable' }));
      });

      it('a page Save while the pick is still saving carries the new channel', async () => {
        const { mock, pickChannel, press, settle } = await renderAbout('pre-release');
        let finish!: () => void;
        mock.setUpdateChannel.mockReturnValue(new Promise<void>(r => (finish = r)));

        await pickChannel('Stable');
        await press('save-btn');
        expect(mock.saveSettings).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ update_channel: 'stable' }));
        finish();
        await settle();
      });

      it('drops an answer for the old channel that lands after a pick', async () => {
        const { mock, q, press, pickChannel, settle } = await renderAbout('pre-release');
        let answer!: (info: typeof onBeta) => void;
        mock.checkForUpdate.mockReturnValue(new Promise(r => (answer = r)));

        await press('check-update-btn');
        await pickChannel('Stable');
        answer({ ...defaultUpdateInfo, channel: 'pre-release' });
        await settle();
        expect(q('update-error-msg')).toBeNull();
        expect(q('update-return-msg')).toBeNull();
      });

      it('names the release it goes back to while installing', async () => {
        const { mock, q, press } = await renderAbout('stable');
        mock.checkForUpdate.mockResolvedValue(onBeta);
        await press('check-update-btn');
        await press('return-to-release-btn');
        expect(q('update-success-msg')?.textContent).toContain('v5.0.1 is installing. KeyLint closes and comes back');
      });

      it('keeps the channel fixed while an install runs', async () => {
        const { mock, select, press, settle } = await renderAbout('stable');
        mock.checkForUpdate.mockResolvedValue(onBeta);
        let done!: (r: { restart_required: boolean }) => void;
        mock.returnToRelease.mockReturnValue(new Promise(r => (done = r)));

        await press('check-update-btn');
        await press('return-to-release-btn');
        expect(select().hasAttribute('disabled')).toBe(true);
        done({ restart_required: false });
        await settle();
        expect(select().hasAttribute('disabled')).toBe(false);
      });
    });

    it('installUpdate() shows standard success when restart_required is false', async () => {
      wailsMock.downloadAndInstall.mockResolvedValue({ restart_required: false });
      const about = aboutOf(fixture);
      about.updateInfo = { ...defaultUpdateInfo, is_available: true, latest_version: '3.7.0' };
      await about.installUpdate();
      expect(about.updateSuccess).toBe(true);
      expect(about.updateRestartRequired).toBe(false);
    });
  });
});

describe('SettingsComponent — Claude Code provider card', () => {
  let fixture: ComponentFixture<SettingsComponent>;
  let el: HTMLElement;
  let wailsMock: ReturnType<typeof createWailsMock>;

  // Renders the AI Providers tab with a given detection result.
  async function render(status: Partial<ClaudeCodeStatus>): Promise<void> {
    wailsMock = createWailsMock();
    wailsMock.loadSettings.mockResolvedValue({ ...defaultSettings });
    wailsMock.getKeyStatus.mockResolvedValue({ ...defaultKeyStatus });
    wailsMock.getClaudeCodeStatus.mockResolvedValue({ ...defaultClaudeCodeStatus, ...status });

    await TestBed.configureTestingModule({
      imports: [SettingsComponent],
      providers: [
        { provide: WailsService, useValue: wailsMock },
        { provide: ActivatedRoute, useValue: makeActivatedRoute('providers') },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(SettingsComponent);
    // Pre-set both async results: letting them land mid-render trips NG0100.
    fixture.componentInstance.settings = { ...defaultSettings };
    fixture.componentInstance.claudeCodeStatus = { ...defaultClaudeCodeStatus, ...status };
    el = fixture.nativeElement;
    fixture.detectChanges();
    await fixture.whenStable();
  }

  beforeEach(() => {
    TestBed.resetTestingModule();
  });

  function text(testid: string): string {
    return el.querySelector(`[data-testid="${testid}"]`)?.textContent?.trim() ?? '';
  }

  it('reports a signed-in CLI with its path and version', async () => {
    await render({ installed: true, loggedIn: true, path: '/home/dev/.local/bin/claude', version: '2.1.274' });

    expect(text('claude-code-status-tag')).toBe('Signed in');
    expect(text('claude-code-detected')).toContain('/home/dev/.local/bin/claude');
    expect(text('claude-code-detected')).toContain('2.1.274');
    expect(el.querySelector('[data-testid="claude-code-signin-hint"]')).toBeNull();
  });

  it('tells an installed but signed-out user what to do', async () => {
    await render({ installed: true, loggedIn: false, path: '/usr/local/bin/claude', version: '2.1.274' });

    expect(text('claude-code-status-tag')).toBe('Not signed in');
    expect(text('claude-code-signin-hint')).toContain('run');
    expect(text('claude-code-signin-hint')).toContain('sign in');
    // The sign-in happens in the user's own terminal, never inside KeyLint.
    expect(text('claude-code-signin-hint')).toContain('never reads or stores your credentials');
  });

  it('reports a machine without the CLI', async () => {
    await render({ installed: false });

    expect(text('claude-code-status-tag')).toBe('Not installed');
    expect(text('claude-code-missing')).toContain('no Claude Code CLI found');
    expect(el.querySelector('[data-testid="claude-code-detected"]')).toBeNull();
  });

  it('says that environment API keys are not passed through to the CLI', async () => {
    await render({ installed: true, loggedIn: true, path: '/usr/local/bin/claude' });

    expect(text('claude-code-env-hint')).toContain('not passed through');
    expect(text('claude-code-env-hint')).toContain('subscription login');
  });

  it('never offers a key editor for the CLI', async () => {
    await render({ installed: true, loggedIn: true, path: '/usr/local/bin/claude' });

    const card = el.querySelector('[data-testid="claude-code-card"]');
    expect(card).not.toBeNull();
    expect(card!.querySelector('input')).toBeNull();
  });

  it('does not force a probe just because the screen opened', async () => {
    // The probe spawns processes and is cached on the Go side. Forcing on load
    // would defeat that for the caller most likely to be hit repeatedly:
    // Settings → Pyramidize → Settings is two navigations.
    await render({ installed: true, loggedIn: true });

    // ngOnInit reaches the probe behind five awaits, so asserting straight
    // after render() finds an empty call list and proves nothing — which is
    // what an earlier version of this test did.
    for (let i = 0; i < 10; i++) {
      await fixture.whenStable();
    }
    fixture.detectChanges();

    expect(wailsMock.getClaudeCodeStatus, 'the probe never ran, so this asserts nothing')
      .toHaveBeenCalled();
    for (const call of wailsMock.getClaudeCodeStatus.mock.calls) {
      expect(call[0] ?? false, 'opening Settings must take the cached answer').toBe(false);
    }
  });

  it('forces a fresh probe when the button is pressed', async () => {
    await render({ installed: true, loggedIn: true });
    wailsMock.getClaudeCodeStatus.mockClear();

    // Through the DOM, so the template binding is covered too: passing force
    // from the component but not from the button would be invisible otherwise.
    // The inner <button>, as a click lands on it in the app.
    const host = el.querySelector('[data-testid="claude-code-recheck"]')!;
    (host.querySelector('button') ?? (host as HTMLElement)).click();
    await fixture.whenStable();

    expect(wailsMock.getClaudeCodeStatus).toHaveBeenCalledWith(true);
  });

  it('re-checks on demand, so signing in elsewhere is picked up', async () => {
    await render({ installed: true, loggedIn: false, path: '/usr/local/bin/claude' });
    expect(text('claude-code-status-tag')).toBe('Not signed in');

    wailsMock.getClaudeCodeStatus.mockResolvedValue({
      ...defaultClaudeCodeStatus, installed: true, loggedIn: true, path: '/usr/local/bin/claude',
    });
    const recheck = el.querySelector<HTMLButtonElement>('[data-testid="claude-code-recheck"] button');
    expect(recheck).not.toBeNull();
    recheck!.click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(text('claude-code-status-tag')).toBe('Signed in');
  });

  it('runs detection itself rather than waiting to be asked', async () => {
    await render({ installed: true, loggedIn: true });
    // ngOnInit awaits five backend calls before it kicks off detection.
    await fixture.whenStable();
    await fixture.whenStable();

    expect(wailsMock.getClaudeCodeStatus).toHaveBeenCalled();
  });

  it('offers the CLI as an active provider', async () => {
    await render({ installed: true, loggedIn: true });

    const values = fixture.componentInstance.providers.map(p => p.value);
    expect(values).toContain('claude-code');
  });
});


describe('SettingsComponent — model selection', () => {
  let fixture: ComponentFixture<SettingsComponent>;
  let component: SettingsComponent;
  let el: HTMLElement;
  let wailsMock: ReturnType<typeof createWailsMock>;

  type StoredModels = Record<string, Partial<{ fix: string; pyramidize: string; fix_effort: string; pyramidize_effort: string }>>;

  /** Fills in the fields the binding type requires, so a test names only what it means. */
  function stored(models: StoredModels): NonNullable<typeof defaultSettings.models> {
    const out: NonNullable<typeof defaultSettings.models> = {};
    for (const [provider, m] of Object.entries(models)) {
      out[provider] = { fix: '', pyramidize: '', fix_effort: '', pyramidize_effort: '', ...m };
    }
    return out;
  }

  async function render(
    source: string = 'live',
    models: StoredModels = {},
    active: string = 'claude',
    listed = defaultModelList.models,
  ): Promise<void> {
    const settings = { ...defaultSettings, active_provider: active, models: stored(models) };
    wailsMock = createWailsMock();
    wailsMock.loadSettings.mockResolvedValue(structuredClone(settings));
    wailsMock.getKeyStatus.mockResolvedValue({ ...defaultKeyStatus });
    wailsMock.listModels.mockResolvedValue({ models: listed, source });

    await TestBed.configureTestingModule({
      imports: [SettingsComponent],
      providers: [
        { provide: WailsService, useValue: wailsMock },
        { provide: ActivatedRoute, useValue: makeActivatedRoute('providers') },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(SettingsComponent);
    component = fixture.componentInstance;
    component.settings = structuredClone(settings);
    el = fixture.nativeElement;
    fixture.detectChanges();
    await fixture.whenStable();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  beforeEach(() => {
    TestBed.resetTestingModule();
  });

  /**
   * Opens a select so its options are in the DOM: the trigger of a fixed
   * list, the chevron of an editable one (its first button either way).
   */
  function openDropdown(testid: string): void {
    el.querySelector<HTMLElement>(`[data-testid="${testid}"] button`)!.click();
    fixture.detectChanges();
  }

  /** The option rows of whichever select is open, in the overlay on <body>. */
  function options(): HTMLElement[] {
    return Array.from(document.querySelectorAll<HTMLElement>('.cdk-overlay-container [role="option"]'));
  }

  /** Each open option's text, its name and its second line run together. */
  function optionTexts(): string[] {
    return options().map(o => o.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  /** An option's first line: what it is called, without the line under it. */
  function optionName(option: Element): string {
    return option.firstElementChild?.textContent?.trim() ?? '';
  }

  function q(testid: string): HTMLElement | null {
    return el.querySelector<HTMLElement>(`[data-testid="${testid}"]`);
  }

  /** Presses a card's "Use this" and lets the switch land. */
  async function clickUse(provider: string): Promise<void> {
    q(`provider-use-${provider}`)!.querySelector('button')!.click();
    await fixture.whenStable();
    await new Promise(r => setTimeout(r));
    fixture.detectChanges();
  }

  /** Opens a select and picks the option with this name. */
  function pick(testid: string, name: string): void {
    openDropdown(testid);
    options().find(o => optionName(o) === name)!.click();
    fixture.detectChanges();
  }

  it('shows the pickers of the provider in use, and only those', async () => {
    await render('live', {}, 'claude');

    expect(q('active-provider-name')?.textContent).toContain('Anthropic API');
    expect(q('model-fix-claude')).not.toBeNull();
    expect(q('model-pyramidize-claude')).not.toBeNull();
    // The old page listed every provider's pickers at once.
    for (const other of ['openai', 'claude-code', 'ollama']) {
      expect(q(`model-fix-${other}`), other).toBeNull();
    }
  });

  it('follows a switch, and switching back restores what was chosen there', async () => {
    await render('live', { claude: { fix: 'claude-sonnet-4-6' }, 'claude-code': { fix: 'opus' } }, 'claude');

    await clickUse('claude-code');
    expect(q('active-provider-name')?.textContent).toContain('Claude Code');
    expect(q('model-fix-claude-code')).not.toBeNull();
    expect(q('model-fix-claude')).toBeNull();
    expect(component.modelFor('claude-code', 'fix')).toBe('opus');

    await clickUse('claude');
    expect(q('model-fix-claude')!.querySelector('input')!.value).toBe('claude-sonnet-4-6');
  });

  it('shows no pickers when no provider is in use', async () => {
    // A value written by a newer build: no card here carries it.
    await render('live', {}, 'vertex');

    expect(q('active-provider')).toBeNull();
    expect(q('providers-summary')?.textContent).toContain('No provider is in use');
  });

  it('asks the backend for each provider list', async () => {
    await render();

    for (const provider of ['openai', 'claude', 'claude-code', 'ollama']) {
      expect(wailsMock.listModels).toHaveBeenCalledWith(provider);
    }
    // Only once it is the provider in use; see the OpenRouter describe.
    expect(wailsMock.listModels).not.toHaveBeenCalledWith('openrouter');
  });

  // Four situations, four sentences. "Not live" as one word would send a user
  // hunting for a network problem when the real answer is an unpasted key, or a
  // daemon that is running fine with nothing pulled.
  it('says the provider could not be reached', async () => {
    await render('unreachable', {}, 'openai');

    expect(q('models-note-openai')?.textContent).toContain('could not be reached');
  });

  it('says a key is missing rather than blaming the network', async () => {
    await render('no-credentials', {}, 'openai');

    const note = q('models-note-openai')?.textContent ?? '';
    expect(note).toContain('add a key');
    expect(note).not.toContain('could not be reached');
  });

  it('says an Ollama daemon has nothing pulled rather than calling it unreachable', async () => {
    wailsMock = createWailsMock();
    const settings = { ...defaultSettings, active_provider: 'ollama', models: {} };
    wailsMock.loadSettings.mockResolvedValue(structuredClone(settings));
    wailsMock.getKeyStatus.mockResolvedValue({ ...defaultKeyStatus });
    wailsMock.listModels.mockImplementation(async (provider: string) =>
      provider === 'ollama'
        ? { models: [], source: 'empty' }
        : { ...defaultModelList, source: 'live' });

    await TestBed.configureTestingModule({
      imports: [SettingsComponent],
      providers: [
        { provide: WailsService, useValue: wailsMock },
        { provide: ActivatedRoute, useValue: makeActivatedRoute('providers') },
      ],
    }).compileComponents();
    fixture = TestBed.createComponent(SettingsComponent);
    component = fixture.componentInstance;
    component.settings = structuredClone(settings);
    el = fixture.nativeElement;
    fixture.detectChanges();
    await fixture.whenStable();
    await fixture.whenStable();
    fixture.detectChanges();

    const note = q('models-note-ollama')?.textContent ?? '';
    expect(note).toContain('No models pulled yet');
    expect(note).not.toContain('could not be reached');
  });

  it('hides the note when the list came from the provider', async () => {
    await render('live', {}, 'openai');

    expect(q('models-note-openai')).toBeNull();
  });

  it('lets a model be typed for the API providers', async () => {
    await render('live', {}, 'openai');

    // An editable select renders a text input; a fixed list does not.
    expect(q('model-fix-openai')!.querySelector('input')).not.toBeNull();
  });

  it('offers only the list for the CLI, whose aliases follow the generation', async () => {
    await render('fixed', {}, 'claude-code');

    expect(q('model-fix-claude-code')).not.toBeNull();
    expect(q('model-fix-claude-code')!.querySelector('input')).toBeNull();
  });

  it('offers KeyLint\'s default as a selectable entry that says what it is today', async () => {
    await render('live', {}, 'claude');

    // The picker shows its placeholder only while the value is null, and this
    // component writes "" — so the default has to be a real option to be
    // reachable at all. It names the alias it stands for and, where the
    // listing says, the model that alias is today.
    openDropdown('model-pyramidize-claude');
    expect(optionTexts()[0]).toContain('Default: Sonnet (latest)');
    expect(optionTexts()[0]).toContain('claude-sonnet-5-5');
  });

  it('names the default in the empty field and the model it runs under it', async () => {
    await render('live', {}, 'claude');

    // The field holds no text for the default (see below), so the placeholder
    // says what the default is and the line under it which model that is now.
    const input = q('model-pyramidize-claude')!.querySelector<HTMLInputElement>('input')!;
    expect(input.value).toBe('');
    expect(input.getAttribute('placeholder')).toBe('Default: Sonnet (latest)');
    expect(q('model-effective-pyramidize')?.textContent?.trim()).toBe('Now claude-sonnet-5-5');
  });

  it('turns choosing the default back from the list into an empty setting', async () => {
    await render('live', { claude: { pyramidize: 'claude-sonnet-4-6' } }, 'claude');

    pick('model-pyramidize-claude', 'Default: Sonnet (latest)');

    expect(component.modelFor('claude', 'pyramidize')).toBe('');
    expect(component.settings!.models!['claude']?.pyramidize).toBe('');
  });

  it('leaves the editable field empty for the default, so typing is not appended to a word', async () => {
    await render('live', {}, 'openai');

    // The field is prefilled with whatever label the selected option carries.
    // A readable one here would mean typing "gpt-4.1" without select-all
    // persists "KeyLint's defaultgpt-4.1".
    const input = q('model-fix-openai')!.querySelector<HTMLInputElement>('input')!;
    expect(input.value).toBe('');

    input.value = input.value + 'gpt-4.1';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(component.modelFor('openai', 'fix')).toBe('gpt-4.1');
  });

  it('shows the model ID in the editable field, not the display name', async () => {
    // Anthropic is the provider whose display names differ from its IDs.
    await render('live', { claude: { fix: 'claude-sonnet-4-6' } }, 'claude');

    // The picker writes optionLabel into this field and submits whatever stands
    // there as the value — so "Sonnet 4.6" here would persist as a model ID no
    // provider knows.
    expect(q('model-fix-claude')!.querySelector<HTMLInputElement>('input')?.value).toBe('claude-sonnet-4-6');
  });

  // The old bug: the option row was a flex row, so name and ID sat side by
  // side with nothing between them ("Sonnet 4.6claude-sonnet-4-6").
  it('puts the readable name and the ID on separate lines in the dropdown', async () => {
    await render('live', {}, 'claude');

    openDropdown('model-fix-claude');
    const option = document.querySelector('[data-testid="model-option-claude-sonnet-4-6"]')!;
    expect(option).not.toBeNull();
    expect(option.getAttribute('role')).toBe('option');
    // Two lines: the name, then the ID, stacked.
    expect(option.children.length).toBe(2);
    expect(optionName(option)).toBe('Sonnet 4.6');
    expect(option.children[1].textContent?.trim()).toBe('claude-sonnet-4-6');
    expect(getComputedStyle(option).flexDirection).toBe('column');

    const alias = document.querySelector('[data-testid="model-option-sonnet"]')!;
    expect(optionName(alias)).toBe('Sonnet (latest)');
    expect(alias.children[1].textContent?.trim()).toBe('claude-sonnet-5-5');
    expect(document.querySelector('[data-testid="model-option-default"]')).not.toBeNull();
  });

  it('shows the readable name alone for a choice in the CLI picker', async () => {
    await render('fixed', { 'claude-code': { fix: 'sonnet' } }, 'claude-code');

    const shown = q('model-fix-claude-code')!.querySelector('[role="combobox"]')?.textContent?.trim();
    expect(shown).toBe('Sonnet (latest)');
  });

  it('never calls a provider list "built-in" when there is no endpoint to ask', async () => {
    await render('fixed', {}, 'claude-code');

    expect(q('models-note-claude-code')).toBeNull();
  });

  it('uses the same provider labels as the provider cards', async () => {
    await render();

    for (const mp of component.modelProviders) {
      const active = component.providers.find(p => p.value === mp.id);
      expect(mp.label, mp.id).toBe(active!.label);
    }
  });

  it('keeps a model the provider does not list, so an unlisted one can be typed', async () => {
    await render('live', {}, 'openai');

    const input = q('model-fix-openai')!.querySelector<HTMLInputElement>('input')!;
    input.value = 'gpt-not-in-any-list';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(component.settings!.models!['openai']?.fix).toBe('gpt-not-in-any-list');
  });

  it('treats an empty field as "use the default" rather than as a model named ""', async () => {
    await render();

    component.setModel('claude', 'pyramidize', '   ');

    expect(component.modelFor('claude', 'pyramidize')).toBe('');
  });

  // ── effort ──

  it('offers an effort per feature where the provider does something with it', async () => {
    for (const provider of ['claude', 'claude-code', 'openai']) {
      TestBed.resetTestingModule();
      await render(provider === 'claude-code' ? 'fixed' : 'live', {}, provider);
      expect(q(`effort-fix-${provider}`), provider).not.toBeNull();
      expect(q(`effort-pyramidize-${provider}`), provider).not.toBeNull();
      expect(q('effort-note'), provider).not.toBeNull();
    }
  });

  it('offers no effort for Ollama, which has nothing to send it to', async () => {
    await render('live', {}, 'ollama');

    expect(q('effort-fix-ollama')).toBeNull();
    expect(q('effort-note')).toBeNull();
  });

  it('starts on the model default and lists the levels the APIs take', async () => {
    await render('live', {}, 'claude');

    openDropdown('effort-fix-claude');
    expect(optionTexts()).toEqual(['Model default', 'Low', 'Medium', 'High', 'Extra high', 'Max']);
  });

  it('stores an effort chosen in the picker, for this provider and feature, and saves it', async () => {
    await render('live', {}, 'claude');

    pick('effort-pyramidize-claude', 'High');

    expect(component.effortFor('claude', 'pyramidize')).toBe('high');
    expect(component.effortFor('claude', 'fix')).toBe('');
    expect(component.effortFor('claude-code', 'pyramidize')).toBe('');

    await component.save();
    expect(wailsMock.saveSettings).toHaveBeenCalledWith(expect.objectContaining({
      models: expect.objectContaining({ claude: expect.objectContaining({ pyramidize_effort: 'high' }) }),
    }));
  });

  it('says Fix keeps a Haiku from reasoning, until an effort is chosen', async () => {
    await render('live', {}, 'claude');
    expect(q('fix-fast-note')?.textContent).toContain('without reasoning');

    pick('effort-fix-claude', 'Low');
    expect(component.effortFor('claude', 'fix')).toBe('low');
    expect(q('fix-fast-note')).toBeNull();
  });

  it('names the default alias even when no list could be loaded', async () => {
    await render('unreachable', {}, 'claude', []);

    const input = q('model-fix-claude')!.querySelector<HTMLInputElement>('input')!;
    expect(input.getAttribute('placeholder')).toBe('Default: Haiku (latest)');
    expect(q('fix-fast-note')?.textContent).toContain('Fix asks Haiku (latest)');
  });

  it('does not promise a quick Fix where the model keeps its own default', async () => {
    await render('live', { claude: { fix: 'sonnet' } }, 'claude');
    expect(q('fix-fast-note')).toBeNull();

    // The CLI has no switch for it, so saying so would be false.
    TestBed.resetTestingModule();
    await render('fixed', {}, 'claude-code');
    expect(q('fix-fast-note')).toBeNull();
  });

  it('re-asks after the Ollama URL is saved, the way saving a key does', async () => {
    await render();
    const before = wailsMock.listModels.mock.calls.length;

    component.settings!.providers = { ...component.settings!.providers, ollama_url: 'http://elsewhere:11434' };
    await component.save();
    await fixture.whenStable();

    // The daemon at the new address has other models pulled, so the old list is
    // not stale — it is the wrong machine's.
    expect(wailsMock.listModels.mock.calls.length).toBeGreaterThan(before);
  });

  it('does not re-ask when a save left the Ollama URL alone', async () => {
    await render();
    const before = wailsMock.listModels.mock.calls.length;

    await component.save();
    await fixture.whenStable();

    expect(wailsMock.listModels.mock.calls.length).toBe(before);
  });

  it('re-asks after a reset, which puts the Ollama URL back to its default', async () => {
    await render();
    const before = wailsMock.listModels.mock.calls.length;

    await component.resetToDefaults();
    await fixture.whenStable();

    expect(wailsMock.listModels.mock.calls.length).toBeGreaterThan(before);
  });

  it('keeps the two features apart', async () => {
    await render();

    component.setModel('claude', 'fix', 'claude-haiku-4-5-20251001');
    component.setModel('claude', 'pyramidize', 'claude-opus-4-6');

    expect(component.modelFor('claude', 'fix')).toBe('claude-haiku-4-5-20251001');
    expect(component.modelFor('claude', 'pyramidize')).toBe('claude-opus-4-6');
  });
});


// "If I have both an Anthropic API key and the Claude Code CLI, I cannot see or
// define which is prioritized." One provider is in use, the AI Providers tab
// shows which, and switching is one click there.
describe('SettingsComponent — which provider is in use', () => {
  let fixture: ComponentFixture<SettingsComponent>;
  let el: HTMLElement;
  let wailsMock: ReturnType<typeof createWailsMock>;

  interface Setup {
    active: string;
    tab?: string;
    keys?: Record<string, KeyStatus['source']>;
    cli?: Partial<ClaudeCodeStatus>;
    ollamaSource?: string;
    ollamaURL?: string;
  }

  async function render(setup: Setup): Promise<void> {
    TestBed.resetTestingModule();
    const settings = {
      ...defaultSettings,
      active_provider: setup.active,
      providers: { ...defaultSettings.providers, ollama_url: setup.ollamaURL ?? '' },
    };
    const cli = { ...defaultClaudeCodeStatus, ...setup.cli };
    wailsMock = createWailsMock();
    wailsMock.loadSettings.mockImplementation(async () => structuredClone(settings));
    wailsMock.getKeyStatus.mockImplementation(async (provider: string) => {
      const source = setup.keys?.[provider];
      return source ? { is_set: true, source } : { ...defaultKeyStatus };
    });
    wailsMock.getClaudeCodeStatus.mockResolvedValue(cli);
    wailsMock.listModels.mockImplementation(async (provider: string) =>
      provider === 'ollama'
        ? { models: [], source: setup.ollamaSource ?? 'live' }
        : { ...defaultModelList, source: 'live' });

    await TestBed.configureTestingModule({
      imports: [SettingsComponent],
      providers: [
        { provide: WailsService, useValue: wailsMock },
        { provide: ActivatedRoute, useValue: makeActivatedRoute(setup.tab ?? 'providers') },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(SettingsComponent);
    // Pre-set the async results: letting them land mid-render trips NG0100.
    fixture.componentInstance.settings = structuredClone(settings);
    fixture.componentInstance.claudeCodeStatus = cli;
    el = fixture.nativeElement;
    fixture.detectChanges();
    await fixture.whenStable();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  function q(testid: string): HTMLElement | null {
    return el.querySelector<HTMLElement>(`[data-testid="${testid}"]`);
  }

  /** Which cards carry the "In use" marker, by provider ID. */
  function inUse(): string[] {
    return Array.from(el.querySelectorAll('[data-testid^="provider-in-use-"]'))
      .map(t => t.getAttribute('data-testid')!.replace('provider-in-use-', ''));
  }

  /** Lets promise chains the fixture does not track run out, then repaints. */
  async function settle(): Promise<void> {
    await fixture.whenStable();
    await new Promise(r => setTimeout(r));
    fixture.detectChanges();
  }

  async function clickUse(provider: string): Promise<void> {
    q(`provider-use-${provider}`)!.querySelector('button')!.click();
    await settle();
  }

  const BOTH = { keys: { claude: 'keyring' as const }, cli: { installed: true, loggedIn: true } };

  it('marks exactly the saved provider as in use, with both configured', async () => {
    await render({ active: 'claude-code', ...BOTH });

    expect(inUse()).toEqual(['claude-code']);
    for (const other of ['openai', 'claude', 'ollama']) {
      expect(q(`provider-use-${other}`), other).not.toBeNull();
    }
    expect(q('provider-use-claude-code')).toBeNull();
    expect(q('providers-summary')!.textContent).toContain('Claude Code (installed CLI)');
  });

  it('gives every offered provider a card, in a stable order', async () => {
    await render({ active: 'openai' });

    const cards = Array.from(el.querySelectorAll('[data-testid^="provider-card-"]'))
      .map(c => c.getAttribute('data-testid'));
    expect(cards).toEqual(['provider-card-claude', 'provider-card-claude-code', 'provider-card-openrouter', 'provider-card-openai', 'provider-card-bedrock', 'provider-card-ollama']);
  });

  it('switches with one click, saving only the provider', async () => {
    await render({ active: 'claude-code', ...BOTH });

    await clickUse('claude');

    expect(wailsMock.setActiveProvider).toHaveBeenCalledTimes(1);
    expect(wailsMock.setActiveProvider).toHaveBeenCalledWith('claude');
    expect(wailsMock.saveSettings).not.toHaveBeenCalled();
    expect(inUse()).toEqual(['claude']);
    expect(q('provider-use-claude-code')).not.toBeNull();
    expect(q('providers-summary')!.textContent).toContain('Anthropic API');
    expect(q('provider-announcement')!.textContent).toContain('KeyLint now uses Anthropic API.');
  });

  // A switch must not commit edits the user has not confirmed, least of all
  // on a tab out of view (Sensitive Logging writes full payloads to the log).
  it('leaves other unsaved edits pending, for the Save button', async () => {
    await render({ active: 'claude-code', ...BOTH });
    fixture.componentInstance.settings!.log_level = 'debug';
    fixture.componentInstance.settings!.sensitive_logging = true;

    await clickUse('claude');

    expect(wailsMock.saveSettings).not.toHaveBeenCalled();
    q('save-btn')!.querySelector('button')!.click();
    await settle();
    expect(wailsMock.saveSettings).toHaveBeenCalledWith(expect.objectContaining({
      active_provider: 'claude',
      sensitive_logging: true,
    }));
  });

  it('keeps the marker where it was when the switch fails, with focus on it', async () => {
    await render({ active: 'claude-code', ...BOTH });
    document.body.appendChild(el);
    wailsMock.setActiveProvider.mockRejectedValueOnce(new Error('disk full'));

    await clickUse('claude');

    expect(inUse()).toEqual(['claude-code']);
    expect(q('provider-switch-error')!.textContent).toContain('disk full');
    expect(document.activeElement).toBe(q('provider-heading-claude-code'));
    el.remove();
  });

  it('shows progress on the pressed card and moves the marker once saved', async () => {
    await render({ active: 'claude-code', ...BOTH });
    let finish!: () => void;
    wailsMock.setActiveProvider.mockImplementationOnce(() => new Promise<void>(r => { finish = r; }));

    q('provider-use-claude')!.querySelector('button')!.click();
    fixture.detectChanges();

    expect(q('provider-use-claude')!.querySelector('button[aria-busy="true"]')).not.toBeNull();
    expect(inUse()).toEqual(['claude-code']);
    finish();
    await settle();
    expect(inUse()).toEqual(['claude']);
  });

  it('runs one switch at a time', async () => {
    await render({ active: 'claude-code', ...BOTH });
    let finish!: () => void;
    wailsMock.setActiveProvider.mockImplementationOnce(() => new Promise<void>(r => { finish = r; }));

    q('provider-use-claude')!.querySelector('button')!.click();
    fixture.detectChanges();
    expect(q('provider-use-openai')!.querySelector('button')!.disabled).toBe(true);
    await fixture.componentInstance.useProvider('openai');
    finish();
    await settle();

    expect(wailsMock.setActiveProvider).toHaveBeenCalledTimes(1);
    expect(inUse()).toEqual(['claude']);
  });

  it('lets a provider without a key be chosen, and says why it will not work yet', async () => {
    await render({ active: 'claude-code', ...BOTH });

    await clickUse('openai');

    expect(inUse()).toEqual(['openai']);
    expect(q('provider-not-ready-openai')!.textContent).toContain('no API key');
  });

  it('warns about a CLI that is not signed in', async () => {
    await render({ active: 'claude-code', cli: { installed: true, loggedIn: false } });

    expect(q('provider-not-ready-claude-code')!.textContent).toContain('not signed in');
  });

  it('warns about a CLI that is not installed', async () => {
    await render({ active: 'claude-code', cli: { installed: false } });

    expect(q('provider-not-ready-claude-code')!.textContent).toContain('not installed');
  });

  it('warns when Ollama cannot be reached, naming the default address for an empty URL', async () => {
    await render({ active: 'ollama', ollamaSource: 'unreachable' });

    expect(q('provider-not-ready-ollama')!.textContent).toContain('http://localhost:11434');
  });

  it('names the configured Ollama address when one is set', async () => {
    await render({ active: 'ollama', ollamaSource: 'unreachable', ollamaURL: 'http://gpu-box:11434' });

    expect(q('provider-not-ready-ollama')!.textContent).toContain('http://gpu-box:11434');
  });

  // An empty field is localhost on the default port, which is where Ollama
  // listens. Warning about it would be a false alarm.
  it('does not warn about a reachable Ollama with an empty URL', async () => {
    await render({ active: 'ollama', ollamaSource: 'live' });

    expect(inUse()).toEqual(['ollama']);
    expect(q('provider-not-ready-ollama')).toBeNull();
  });

  it('does not warn about the provider in use when it works', async () => {
    await render({ active: 'claude', ...BOTH });

    expect(inUse()).toEqual(['claude']);
    expect(el.querySelector('[data-testid^="provider-not-ready-"]')).toBeNull();
  });

  // The status tags already say "no key"; a warning on every unused card
  // would bury the one that matters.
  it('keeps warnings to the card in use', async () => {
    await render({ active: 'claude-code', cli: { installed: true, loggedIn: true } });

    expect(q('key-status-openai')!.textContent).toBe('No key yet');
    expect(q('provider-not-ready-openai')).toBeNull();
  });

  it('gives the focus back to Edit key when the edit is cancelled or saved', async () => {
    await render({ active: 'claude', keys: { claude: 'keyring' } });
    // Focus only lands in a document.
    document.body.appendChild(el);
    try {
      const edit = () => q('key-edit-claude')!.querySelector('button')!;
      for (const leave of [
        () => q('key-cancel-claude')!.querySelector('button')!.click(),
        () => q('key-input-claude')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })),
        () => {
          const input = q('key-input-claude') as HTMLInputElement;
          input.value = 'sk-new';
          input.dispatchEvent(new Event('input'));
          fixture.detectChanges();
          q('key-save-claude')!.querySelector('button')!.click();
        },
      ]) {
        edit().click();
        await settle();
        expect(document.activeElement).toBe(q('key-input-claude'));
        leave();
        await settle();
        expect(q('key-input-claude')).toBeNull();
        expect(document.activeElement).toBe(edit());
      }
    } finally {
      el.remove();
    }
  });

  // #61: after starting Ollama the card kept saying it was not running until
  // the page was left and opened again.
  describe('Ollama started while Settings is open', () => {
    const started = () => wailsMock.refreshModels.mockResolvedValue({
      ...defaultModelList, models: [{ ...defaultModelList.models[0], id: 'llama3' }], source: 'live',
    });

    it('Check again asks past the cached failure and shows what it found', async () => {
      await render({ active: 'ollama', ollamaSource: 'unreachable' });
      expect(q('provider-not-ready-ollama')).not.toBeNull();
      started();
      q('ollama-recheck')!.querySelector('button')!.click();
      await settle();

      expect(wailsMock.refreshModels).toHaveBeenCalledWith('ollama');
      expect(q('ollama-status-tag')!.textContent).toContain('Running at');
      expect(q('provider-not-ready-ollama')).toBeNull();
      expect(fixture.componentInstance.optionsFor('ollama', 'fix').map(o => o.id)).toContain('llama3');
    });

    it('the note about the failed fix goes once Ollama is found, whoever asked', async () => {
      await render({ active: 'ollama', ollamaSource: 'unreachable' });
      fixture.componentInstance.silentFixNote = { title: 'Ollama is not running', message: 'Start it.', target: 'providers', source: '' } as never;
      fixture.debugElement.injector.get(ChangeDetectorRef).markForCheck();
      fixture.detectChanges();
      expect(q('silent-fix-note')).not.toBeNull();

      started();
      window.dispatchEvent(new Event('focus'));
      await settle();
      expect(q('ollama-status-tag')!.textContent).toContain('Running at');
      expect(q('silent-fix-note')).toBeNull();
    });

    // The click that brings the window back is a focus first, then the click.
    it('Check again shows that it works when the window focus asked first', async () => {
      await render({ active: 'ollama', ollamaSource: 'unreachable' });
      let answer!: (list: unknown) => void;
      wailsMock.refreshModels.mockReturnValue(new Promise(resolve => { answer = resolve; }));
      const button = () => q('ollama-recheck')!.querySelector('button')!;

      window.dispatchEvent(new Event('focus'));
      expect(button().getAttribute('aria-busy')).not.toBe('true');
      button().click();
      expect(button().getAttribute('aria-busy')).toBe('true');
      expect(wailsMock.refreshModels).toHaveBeenCalledTimes(1);

      answer({ models: [], source: 'unreachable' });
      await settle();
      expect(button().getAttribute('aria-busy')).not.toBe('true');
    });

    it('coming back to the window asks by itself', async () => {
      await render({ active: 'claude', ollamaSource: 'unreachable' });
      started();
      window.dispatchEvent(new Event('focus'));
      await settle();
      expect(q('ollama-status-tag')!.textContent).toContain('Running at');

      // Found: from here on there is nothing to look for.
      window.dispatchEvent(new Event('focus'));
      await settle();
      expect(wailsMock.refreshModels).toHaveBeenCalledTimes(1);
    });
  });

  it('says when an environment variable supplies the key, and which one', async () => {
    await render({ active: 'claude', keys: { claude: 'env' } });

    expect(q('key-status-claude')!.textContent).toContain('Key from the environment');
    expect(q('key-env-hint-claude')!.textContent).toContain('ANTHROPIC_API_KEY');
    // Positive first: the row is there, it only offers no key editing.
    expect(q('key-status-claude')).not.toBeNull();
    expect(q('key-edit-claude')).toBeNull();
    expect(q('key-clear-claude')).toBeNull();
    expect(q('provider-not-ready-claude')).toBeNull();
  });

  it('does not save a half-typed Ollama URL with a switch', async () => {
    await render({ active: 'claude', ...BOTH });

    const input = q('provider-card-ollama')!.querySelector<HTMLInputElement>('[data-testid="ollama-url-input"]')!;
    input.value = 'http://gpu-bo';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    await clickUse('ollama');

    expect(wailsMock.setActiveProvider).toHaveBeenCalledWith('ollama');
    expect(wailsMock.saveSettings).not.toHaveBeenCalled();
    expect((q('ollama-url-input') as HTMLInputElement).value).toBe('http://gpu-bo');
  });

  it('holds Save and Reset while a switch is saving', async () => {
    await render({ active: 'claude-code', ...BOTH });
    let finish!: () => void;
    wailsMock.setActiveProvider.mockImplementationOnce(() => new Promise<void>(r => { finish = r; }));

    q('provider-use-claude')!.querySelector('button')!.click();
    fixture.detectChanges();

    expect(q('save-btn')!.querySelector('button')!.disabled).toBe(true);
    expect(q('reset-btn')!.querySelector('button')!.disabled).toBe(true);
    finish();
    await settle();
    expect(q('save-btn')!.querySelector('button')!.disabled).toBe(false);
  });

  it('does not let a reset start in the middle of a switch', async () => {
    await render({ active: 'claude-code', ...BOTH });
    let finish!: () => void;
    wailsMock.setActiveProvider.mockImplementationOnce(() => new Promise<void>(r => { finish = r; }));

    q('provider-use-claude')!.querySelector('button')!.click();
    fixture.detectChanges();
    q('reset-btn')!.querySelector('button')!.click();
    finish();
    await settle();

    expect(wailsMock.resetSettings).not.toHaveBeenCalled();
    expect(inUse()).toEqual(['claude']);
  });

  it('holds every "Use this" while a reset runs', async () => {
    await render({ active: 'claude-code', ...BOTH });
    let finish!: () => void;
    wailsMock.resetSettings.mockImplementationOnce(() => new Promise<void>(r => { finish = r; }));

    q('reset-btn')!.querySelector('button')!.click();
    fixture.detectChanges();
    q('reset-confirm-btn')!.querySelector('button')!.click();
    fixture.detectChanges();

    for (const p of ['openai', 'claude', 'ollama']) {
      expect(q(`provider-use-${p}`)!.querySelector('button')!.disabled, p).toBe(true);
    }
    await fixture.componentInstance.useProvider('claude');
    expect(wailsMock.setActiveProvider).not.toHaveBeenCalled();
    finish();
    await settle();
    expect(q('provider-use-claude')!.querySelector('button')!.disabled).toBe(false);
  });

  describe('Reset to Defaults asks first', () => {
    beforeEach(async () => render({ active: 'claude-code', ...BOTH }));

    async function clickBtn(testid: string): Promise<void> {
      q(testid)!.querySelector('button')!.click();
      await settle();
    }

    it('shows what is reset and what is kept, and does nothing yet', async () => {
      await clickBtn('reset-btn');
      expect(q('reset-confirm')).toBeTruthy();
      const detail = q('reset-confirm-detail')!.textContent!;
      expect(detail).toContain('Shortcuts');
      expect(detail).toContain('API keys');
      expect(detail).toContain('provider in use');
      expect(detail).toContain('completed setup');
      expect(wailsMock.resetSettings).not.toHaveBeenCalled();
      // Cancel has focus, so a stray Enter does not reset.
      expect(document.activeElement).toBe(q('reset-cancel-btn')!.querySelector('button'));
    });

    it('Cancel leaves everything untouched', async () => {
      await clickBtn('reset-btn');
      await clickBtn('reset-cancel-btn');
      expect(q('reset-confirm')).toBeFalsy();
      expect(q('reset-btn')).toBeTruthy();
      expect(wailsMock.resetSettings).not.toHaveBeenCalled();
    });

    it('Escape cancels too', async () => {
      await clickBtn('reset-btn');
      q('reset-confirm')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await settle();
      expect(q('reset-confirm')).toBeFalsy();
      expect(wailsMock.resetSettings).not.toHaveBeenCalled();
    });

    it('Reset resets, once', async () => {
      await clickBtn('reset-btn');
      await clickBtn('reset-confirm-btn');
      expect(wailsMock.resetSettings).toHaveBeenCalledTimes(1);
      expect(q('reset-confirm')).toBeFalsy();
    });
  });

  it('holds every "Use this" while a save runs', async () => {
    await render({ active: 'claude-code', ...BOTH });
    let finish!: () => void;
    wailsMock.saveSettings.mockImplementationOnce(() => new Promise<void>(r => { finish = r; }));

    q('save-btn')!.querySelector('button')!.click();
    fixture.detectChanges();

    expect(q('provider-use-claude')!.querySelector('button')!.disabled).toBe(true);
    finish();
    await settle();
    expect(q('provider-use-claude')!.querySelector('button')!.disabled).toBe(false);
  });

  it('names the provider on each "Use this" button, keeping the visible words first', async () => {
    await render({ active: 'claude-code', ...BOTH });

    expect(q('provider-use-claude')!.querySelector('button')!.getAttribute('aria-label')).toBe('Use this: Anthropic API');
  });

  it('moves focus to the heading of the card it marks, since the pressed button goes away', async () => {
    await render({ active: 'claude-code', ...BOTH });
    document.body.appendChild(el);

    await clickUse('claude');

    expect(document.activeElement).toBe(q('provider-heading-claude'));
    expect(document.activeElement!.textContent).toContain('Anthropic API');
    el.remove();
  });

  it('clears a failed switch\'s error once a later save goes through', async () => {
    await render({ active: 'claude-code', ...BOTH });
    wailsMock.setActiveProvider.mockRejectedValueOnce(new Error('disk full'));
    await clickUse('claude');
    expect(q('provider-switch-error')).not.toBeNull();

    q('save-btn')!.querySelector('button')!.click();
    await settle();

    expect(q('provider-switch-error')).toBeNull();
  });

  it('announces a failed switch once, through the error, not the live region too', async () => {
    await render({ active: 'claude-code', ...BOTH });
    wailsMock.setActiveProvider.mockRejectedValueOnce(new Error('disk full'));

    await clickUse('claude');

    expect(q('provider-switch-error')!.querySelector('[role="alert"]')).not.toBeNull();
    expect(q('provider-announcement')!.textContent!.trim()).toBe('');
  });

  it('focuses the error after a failed switch when no card is in use', async () => {
    await render({ active: 'vertex', ...BOTH });
    document.body.appendChild(el);
    wailsMock.setActiveProvider.mockRejectedValueOnce(new Error('disk full'));

    await clickUse('claude');

    expect(document.activeElement).toBe(q('provider-switch-error'));
    el.remove();
  });

  it('clears an earlier Save error once a switch goes through', async () => {
    await render({ active: 'claude-code', ...BOTH });
    wailsMock.saveSettings.mockRejectedValueOnce(new Error('disk full'));
    await fixture.componentInstance.save();
    fixture.detectChanges();
    expect(q('save-error')).not.toBeNull();

    await clickUse('claude');

    expect(q('save-error')).toBeNull();
  });

  it('re-probes the CLI when switching to it, bypassing the cached answer', async () => {
    await render({ active: 'claude', ...BOTH });
    wailsMock.getClaudeCodeStatus.mockClear();

    await clickUse('claude-code');

    expect(wailsMock.getClaudeCodeStatus).toHaveBeenCalledWith(true);
  });

  it('re-reads the key status when switching to an API provider', async () => {
    await render({ active: 'claude-code', ...BOTH });
    wailsMock.getKeyStatus.mockClear();
    wailsMock.getKeyStatus.mockResolvedValue({ is_set: true, source: 'keyring' });

    await clickUse('openai');

    expect(wailsMock.getKeyStatus).toHaveBeenCalledWith('openai');
    expect(q('key-status-openai')!.textContent).toContain('Key saved');
    expect(q('provider-not-ready-openai')).toBeNull();
  });

  it('shows a failed Save beside the button instead of throwing', async () => {
    await render({ active: 'claude-code', ...BOTH });
    wailsMock.saveSettings.mockRejectedValueOnce(new Error('disk full'));

    await expect(fixture.componentInstance.save()).resolves.toBeUndefined();
    fixture.detectChanges();

    expect(q('save-error')!.textContent).toContain('disk full');
    expect(q('saved-banner')).toBeNull();
  });

  // Presets are saved by the backend on their own. Save sends the whole
  // settings object, so a stale preset list in it would undo the change.
  it('does not undo a preset added in the same visit when saving', async () => {
    await render({ active: 'claude-code', ...BOTH });
    const added = { sourceApp: 'Outlook', documentType: 'email' };
    wailsMock.getAppPresets.mockResolvedValue([added]);
    const presets: AppPresetsComponent = fixture.debugElement.query(By.directive(AppPresetsComponent)).componentInstance;
    presets.startAdd();
    presets.addDraft = { ...added };
    await presets.saveAdd();

    await fixture.componentInstance.save();

    expect(wailsMock.saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({
      app_presets: [added],
    }));
  });

  it('drops the old address\'s Ollama warning once a new URL is saved', async () => {
    await render({ active: 'ollama', ollamaSource: 'unreachable' });
    expect(q('provider-not-ready-ollama')).not.toBeNull();
    // The new address has not answered yet.
    wailsMock.listModels.mockImplementation(() => new Promise(() => {}));

    const input = q('ollama-url-input') as HTMLInputElement;
    input.value = 'http://gpu-box:11434';
    input.dispatchEvent(new Event('input'));
    q('save-btn')!.querySelector('button')!.click();
    await settle();

    expect(q('provider-not-ready-ollama')).toBeNull();
  });

  describe('General tab', () => {
    it('names the provider in use instead of offering a dropdown', async () => {
      await render({ active: 'claude-code', tab: 'general', ...BOTH });

      expect(q('provider-pointer-text')!.textContent).toContain('Claude Code (installed CLI)');
      expect(q('active-provider-select')).toBeNull();
    });

    it('opens the AI Providers tab from the pointer', async () => {
      await render({ active: 'claude-code', tab: 'general', ...BOTH });
      const providersPanel = () => el.querySelector<HTMLElement>('[role="tabpanel"][data-active="true"]');
      expect(providersPanel()!.contains(q('provider-pointer'))).toBe(true);

      q('provider-pointer-link')!.click();
      fixture.detectChanges();
      await fixture.whenStable();
      fixture.detectChanges();

      expect(providersPanel()!.contains(q('provider-card-claude'))).toBe(true);
    });

    // The tabs are two-way bound. One-way, a deep link to AI Providers would
    // leave the property on "providers" after the user clicked General, and
    // the pointer setting it to "providers" again would change nothing.
    it('opens AI Providers from the pointer after a deep link and a tab click', async () => {
      await render({ active: 'claude-code', tab: 'providers', ...BOTH });
      const activePanel = () => el.querySelector<HTMLElement>('[role="tabpanel"][data-active="true"]');
      const generalTab = Array.from(el.querySelectorAll<HTMLElement>('[role="tab"]'))
        .find(t => t.textContent?.trim() === 'General')!;

      generalTab.click();
      await settle();
      expect(activePanel()!.contains(q('provider-pointer'))).toBe(true);

      q('provider-pointer-link')!.click();
      await settle();
      expect(activePanel()!.contains(q('provider-card-claude'))).toBe(true);
    });

    it('moves focus to the AI Providers tab, out of the panel that hides', async () => {
      await render({ active: 'claude-code', tab: 'general', ...BOTH });
      document.body.appendChild(el);

      q('provider-pointer-link')!.click();
      await fixture.whenStable();

      expect(document.activeElement).toBe(q('providers-summary'));
      el.remove();
    });

    it('repeats the warning when the provider in use cannot work', async () => {
      await render({ active: 'claude', tab: 'general' });

      expect(q('provider-pointer-problem')!.textContent).toContain('no API key');
    });

    it('stays quiet when the provider in use works', async () => {
      await render({ active: 'claude', tab: 'general', ...BOTH });

      expect(q('provider-pointer-problem')).toBeNull();
      expect(q('provider-unavailable')).toBeNull();
    });
  });
});


// AWS Bedrock (roadmap E6, #22/#23): a key or this computer's AWS sign-in, a
// region, and the routing — the user's explicit choice (owner decision
// 2026-10-15). The connection saves on change; the key goes to the keyring.
describe('SettingsComponent — AWS Bedrock', () => {
  let fixture: ComponentFixture<SettingsComponent>;
  let component: SettingsComponent;
  let el: HTMLElement;
  let wailsMock: ReturnType<typeof createWailsMock>;

  interface Setup {
    active?: string;
    tab?: string;
    providers?: Partial<AppSettingsProviders>;
    key?: KeyStatus;
  }

  async function render(setup: Setup = {}): Promise<void> {
    TestBed.resetTestingModule();
    const settings = {
      ...defaultSettings,
      active_provider: setup.active ?? 'bedrock',
      models: {},
      providers: { ...defaultSettings.providers, ...setup.providers },
    };
    wailsMock = createWailsMock();
    wailsMock.loadSettings.mockImplementation(async () => structuredClone(settings));
    wailsMock.getKeyStatus.mockImplementation(async (p: string) =>
      p === 'bedrock' && setup.key ? setup.key : { ...defaultKeyStatus });
    wailsMock.listModels.mockImplementation(async (p: string) =>
      p === 'bedrock' ? structuredClone(bedrockModelList) : { ...defaultModelList });

    await TestBed.configureTestingModule({
      imports: [SettingsComponent],
      providers: [
        { provide: WailsService, useValue: wailsMock },
        { provide: ActivatedRoute, useValue: makeActivatedRoute(setup.tab ?? 'providers') },
      ],
    }).compileComponents();
    fixture = TestBed.createComponent(SettingsComponent);
    component = fixture.componentInstance;
    component.settings = structuredClone(settings);
    el = fixture.nativeElement;
    fixture.detectChanges();
    await component.ngOnInit();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  const q = (testid: string) => el.querySelector<HTMLElement>(`[data-testid="${testid}"]`);
  const radio = (testid: string) => el.querySelector<HTMLInputElement>(`[data-testid="${testid}"]`)!;

  async function settle(): Promise<void> {
    await fixture.whenStable();
    await new Promise(r => setTimeout(r));
    fixture.detectChanges();
  }

  it('lists AWS Bedrock after OpenAI, and switches to it with one click', async () => {
    await render({ active: 'openai' });

    const cards = Array.from(el.querySelectorAll('[data-testid^="provider-card-"]'))
      .map(c => c.getAttribute('data-testid')!.replace('provider-card-', ''));
    expect(cards).toEqual(['claude', 'claude-code', 'openrouter', 'openai', 'bedrock', 'ollama']);
    expect(q('provider-heading-bedrock')?.textContent).toContain('AWS Bedrock');

    q('provider-use-bedrock')!.querySelector('button')!.click();
    await settle();
    expect(wailsMock.setActiveProvider).toHaveBeenCalledWith('bedrock');
    expect(q('provider-in-use-bedrock')).not.toBeNull();
  });

  // Privacy: opening Settings sends AWS nothing. The regions and the models
  // come from the build; no test call is made unless the user clicks.
  it('asks AWS nothing on opening', async () => {
    await render();

    expect(wailsMock.getBedrockRegions).toHaveBeenCalled();
    expect(wailsMock.testBedrock).not.toHaveBeenCalled();
    // Nor is anything saved just by looking.
    expect(wailsMock.setBedrock).not.toHaveBeenCalled();
  });

  it('says what is missing: a region first, then the key', async () => {
    await render();
    expect(q('bedrock-status')!.textContent).toContain('No region chosen yet');
    expect(q('provider-not-ready-bedrock')!.textContent).toContain('choose a region');

    await render({ providers: { aws_region: 'eu-central-1' } });
    expect(q('bedrock-status')!.textContent).toContain('No key yet');
    expect(q('bedrock-status')!.textContent).toContain('Europe (Frankfurt)');
    expect(q('provider-not-ready-bedrock')!.textContent).toContain('no API key');
    expect(q('key-edit-bedrock')).not.toBeNull();
  });

  // Whether the sign-in works can only be known by trying; a region is enough.
  it("treats this computer's AWS sign-in as set up without a key", async () => {
    await render({ providers: { aws_region: 'us-east-1', bedrock_auth: 'aws-signin', aws_profile: 'work' } });

    expect(q('bedrock-status')!.textContent).toContain("This computer's AWS sign-in");
    expect(q('bedrock-status')!.textContent).toContain('profile work');
    expect(q('provider-not-ready-bedrock')).toBeNull();
    expect(q('key-edit-bedrock')).toBeNull();
  });

  it('saves a change to the connection at once, and a later Save keeps it', async () => {
    await render({ providers: { aws_region: 'eu-central-1' } });

    radio('bedrock-routing-global').click();
    await settle();
    expect(wailsMock.setBedrock).toHaveBeenCalledWith({ region: 'eu-central-1', auth: 'api-key', profile: '', routing: 'global' });
    expect(q('bedrock-saved')?.textContent).toContain('Saved');

    q('save-btn')!.querySelector('button')!.click();
    await settle();
    expect(wailsMock.saveSettings).toHaveBeenCalledWith(expect.objectContaining({
      providers: expect.objectContaining({ aws_region: 'eu-central-1', bedrock_routing: 'global' }),
    }));
  });

  // After a failure the card shows what the backend has — read back, not
  // assumed: an earlier save may have landed meanwhile (review of the PR).
  it('shows the saved connection, read back, when saving fails', async () => {
    await render({ providers: { aws_region: 'eu-central-1' } });
    wailsMock.setBedrock.mockRejectedValueOnce(new Error('disk full'));
    wailsMock.loadSettings.mockResolvedValueOnce({
      ...defaultSettings, active_provider: 'bedrock',
      providers: { ...defaultSettings.providers, aws_region: 'eu-central-1', bedrock_auth: 'aws-signin' },
    });

    radio('bedrock-routing-global').click();
    await settle();

    expect(q('bedrock-save-error')!.textContent).toContain('disk full');
    expect(radio('bedrock-routing-geo').checked).toBe(true);
    expect(radio('bedrock-auth-signin').checked).toBe(true);
    expect(component.settings!.providers.bedrock_routing).not.toBe('global');
    expect(component.settings!.providers.bedrock_auth).toBe('aws-signin');
  });

  it('asks for Worldwide in a region that routes only worldwide', async () => {
    await render({ providers: { aws_region: 'ap-south-1', bedrock_auth: 'aws-signin' } });
    expect(q('provider-not-ready-bedrock')!.textContent).toContain('choose Worldwide');
    expect(q('bedrock-test')!.querySelector('button')!.disabled).toBe(true);

    radio('bedrock-routing-global').click();
    await settle();
    expect(wailsMock.setBedrock).toHaveBeenCalledWith({ region: 'ap-south-1', auth: 'aws-signin', profile: '', routing: 'global' });
    expect(q('provider-not-ready-bedrock')).toBeNull();
  });

  it('forgets an old test result once a Bedrock model changes', async () => {
    await render({ providers: { aws_region: 'eu-central-1', bedrock_auth: 'aws-signin' } });
    q('bedrock-test')!.querySelector('button')!.click();
    await settle();
    expect(q('bedrock-test-result')).not.toBeNull();

    // Called as the picker's event would; a plain field set from a test is
    // marked first (testing.md, zoneless).
    component.onModelChange('bedrock', { feature: 'fix', value: 'anthropic.claude-sonnet-5-5' });
    fixture.debugElement.injector.get(ChangeDetectorRef).markForCheck();
    fixture.detectChanges();
    expect(q('bedrock-test-result')).toBeNull();
  });

  it('tests the connection only when asked, and says where the call went', async () => {
    await render({ providers: { aws_region: 'eu-central-1' }, key: { is_set: true, source: 'keyring' } });
    expect(wailsMock.testBedrock).not.toHaveBeenCalled();

    q('bedrock-test')!.querySelector('button')!.click();
    await settle();

    expect(wailsMock.testBedrock).toHaveBeenCalledTimes(1);
    expect(q('bedrock-test-result')!.textContent).toContain('Connected');
    expect(q('bedrock-test-result')!.dataset['state']).toBe('ok');
    expect(q('bedrock-test-result')!.textContent).toContain('eu.anthropic.claude-haiku-5-5');
  });

  it('shows why a test failed, in the backend\'s words', async () => {
    await render({ providers: { aws_region: 'eu-central-1', bedrock_auth: 'aws-signin' } });
    wailsMock.testBedrock.mockRejectedValueOnce(new Error('AWS Bedrock error 403: access to eu.anthropic.claude-haiku-5-5 in eu-central-1 was denied'));

    q('bedrock-test')!.querySelector('button')!.click();
    await settle();

    expect(q('bedrock-test-result')!.textContent).toContain('403');
    expect(q('bedrock-test-result')!.dataset['state']).toBe('error');
  });

  it('cannot test before there is anything to test', async () => {
    await render();

    expect(q('bedrock-test')!.querySelector('button')!.disabled).toBe(true);
  });

  it('forgets an old test result once the connection changes', async () => {
    await render({ providers: { aws_region: 'eu-central-1', bedrock_auth: 'aws-signin' } });
    q('bedrock-test')!.querySelector('button')!.click();
    await settle();
    expect(q('bedrock-test-result')).not.toBeNull();

    radio('bedrock-routing-global').click();
    await settle();
    expect(q('bedrock-test-result')).toBeNull();
  });

  it('offers the known models, says where they come from, and takes other IDs', async () => {
    await render({ providers: { aws_region: 'eu-central-1' } });

    expect(q('model-fix-bedrock')!.querySelector('input')!.placeholder).toBe('Default: Claude Haiku 5.5');
    expect(q('model-pyramidize-bedrock')!.querySelector('input')!.placeholder).toBe('Default: Claude Sonnet 5.5');
    expect(el.textContent).toContain('KeyLint does not ask AWS for a model list');
    expect(q('fix-fast-note')).not.toBeNull();
  });

  it('names AWS_BEARER_TOKEN_BEDROCK as a key from the environment', async () => {
    await render({ providers: { aws_region: 'eu-central-1' }, key: { is_set: true, source: 'env' } });

    expect(q('bedrock-status')!.textContent).toContain('AWS_BEARER_TOKEN_BEDROCK');
    expect(q('key-edit-bedrock')).toBeNull();
    expect(el.textContent).toContain('AWS_BEARER_TOKEN_BEDROCK');
  });

  it("repeats what is missing on the General tab's pointer", async () => {
    await render({ tab: 'general' });

    expect(q('provider-pointer-text')!.textContent).toContain('AWS Bedrock');
    expect(q('provider-pointer-problem')!.textContent).toContain('choose a region');
  });

  it('keeps the connection across a reset, and says so before asking', async () => {
    await render({ providers: { aws_region: 'eu-central-1' } });

    q('reset-btn')!.querySelector('button')!.click();
    fixture.detectChanges();
    expect(q('reset-confirm-detail')!.textContent).toContain('the AWS Bedrock connection');
  });
});


// Only the dark theme is styled (#24). A dropdown with one entry is not a
// choice, so the control is gone until a light theme exists (#25).
describe('SettingsComponent — theme', () => {
  let fixture: ComponentFixture<SettingsComponent>;
  let component: SettingsComponent;
  let el: HTMLElement;
  let wailsMock: ReturnType<typeof createWailsMock>;

  async function render(themePreference: string): Promise<void> {
    TestBed.resetTestingModule();
    wailsMock = createWailsMock();
    wailsMock.loadSettings.mockResolvedValue({ ...defaultSettings, theme_preference: themePreference });
    wailsMock.getKeyStatus.mockResolvedValue({ ...defaultKeyStatus });

    await TestBed.configureTestingModule({
      imports: [SettingsComponent],
      providers: [
        { provide: WailsService, useValue: wailsMock },
        { provide: ActivatedRoute, useValue: makeActivatedRoute() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(SettingsComponent);
    component = fixture.componentInstance;
    component.settings = { ...defaultSettings, theme_preference: themePreference };
    el = fixture.nativeElement;
    fixture.detectChanges();
    await fixture.whenStable();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('shows no theme control on the General tab', async () => {
    await render('dark');

    const labels = Array.from(el.querySelectorAll('label')).map(l => l.textContent?.trim());
    expect(labels).toContain('Start on boot');
    expect(labels).not.toContain('Theme');
  });

  // The field stays in the model for #25; saving must not rewrite it.
  it('saves a stored theme preference unchanged', async () => {
    await render('light');

    await component.save();

    expect(wailsMock.saveSettings).toHaveBeenCalledWith(
      expect.objectContaining({ theme_preference: 'light' }),
    );
  });
});

describe('SettingsComponent — OpenRouter', () => {
  let fixture: ComponentFixture<SettingsComponent>;
  let component: SettingsComponent;
  let el: HTMLElement;
  let wailsMock: ReturnType<typeof createWailsMock>;

  /** OpenRouter's catalogue as ListModels hands it over: its names, explicit IDs. */
  const CATALOGUE = [
    { id: 'anthropic/claude-haiku-5.5', label: 'Anthropic: Claude Haiku 5.5', resolved: '' },
    { id: 'anthropic/claude-sonnet-5.5', label: 'Anthropic: Claude Sonnet 5.5', resolved: '' },
    { id: 'openai/gpt-6-luna', label: 'OpenAI: GPT-6 Luna', resolved: '' },
    { id: 'google/gemini-3.8-flash', label: 'Google: Gemini 3.8 Flash', resolved: '' },
  ];

  async function render(opts: { active?: string; key?: KeyStatus } = {}): Promise<void> {
    TestBed.resetTestingModule();
    const settings = { ...defaultSettings, active_provider: opts.active ?? 'openrouter', models: {} };
    wailsMock = createWailsMock();
    wailsMock.loadSettings.mockResolvedValue(structuredClone(settings));
    wailsMock.getKeyStatus.mockImplementation(async (p: string) =>
      p === 'openrouter' && opts.key ? opts.key : { ...defaultKeyStatus });
    // The catalogue is public, so it is live whether or not a key is set.
    wailsMock.listModels.mockImplementation(async (p: string) =>
      p === 'openrouter' ? { models: CATALOGUE, source: 'live' } : { ...defaultModelList });

    await TestBed.configureTestingModule({
      imports: [SettingsComponent],
      providers: [
        { provide: WailsService, useValue: wailsMock },
        { provide: ActivatedRoute, useValue: makeActivatedRoute('providers') },
      ],
    }).compileComponents();
    fixture = TestBed.createComponent(SettingsComponent);
    component = fixture.componentInstance;
    component.settings = structuredClone(settings);
    el = fixture.nativeElement;
    fixture.detectChanges();
    await component.ngOnInit();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  const q = (testid: string) => el.querySelector<HTMLElement>(`[data-testid="${testid}"]`);
  const listed = () => Array.from(document.querySelectorAll('.cdk-overlay-container [role="option"] .kl-option-label'))
    .map(l => l.textContent?.trim());

  // Privacy (review of #134): the catalogue needs no key, so nothing else
  // would stop every Settings visit from calling openrouter.ai. A user on
  // another provider sends it nothing.
  it('has a connection card that takes a key, and asks openrouter.ai nothing while another provider is in use', async () => {
    await render({ active: 'openai' });

    expect(wailsMock.getKeyStatus).toHaveBeenCalledWith('openrouter');
    expect(wailsMock.listModels).toHaveBeenCalledWith('openai');
    expect(wailsMock.listModels).not.toHaveBeenCalledWith('openrouter');
    expect(q('provider-heading-openrouter')?.textContent).toContain('OpenRouter');
    expect(q('key-status-openrouter')?.textContent).toContain('No key yet');
    expect(q('key-edit-openrouter')).not.toBeNull();
  });

  it('names OPENROUTER_API_KEY when the key comes from the environment', async () => {
    await render({ active: 'openai', key: { is_set: true, source: 'env' } });

    expect(q('key-env-hint-openrouter')?.textContent).toContain('OPENROUTER_API_KEY');
    expect(q('key-edit-openrouter')).toBeNull();
  });

  it('saves a pasted key to the keyring, still without asking for the catalogue while not in use', async () => {
    await render({ active: 'openai' });
    const pk = component.keyFor('openrouter')!;
    pk.draftKey = 'sk-or-v1-test';
    wailsMock.getKeyStatus.mockResolvedValue({ is_set: true, source: 'keyring' });
    await component.saveKey(pk);
    await fixture.whenStable();

    expect(wailsMock.setKey).toHaveBeenCalledWith('openrouter', 'sk-or-v1-test');
    expect(pk.status?.is_set).toBe(true);
    expect(wailsMock.listModels).not.toHaveBeenCalledWith('openrouter');
  });

  it('loads the catalogue the moment OpenRouter is chosen', async () => {
    await render({ active: 'openai' });
    expect(wailsMock.listModels).not.toHaveBeenCalledWith('openrouter');

    q('provider-use-openrouter')!.querySelector('button')!.click();
    await fixture.whenStable();
    await new Promise(r => setTimeout(r));
    await fixture.whenStable();
    fixture.detectChanges();

    expect(wailsMock.setActiveProvider).toHaveBeenCalledWith('openrouter');
    expect(wailsMock.listModels).toHaveBeenCalledWith('openrouter');
    expect(q('model-fix-openrouter')!.querySelector('input')!.placeholder).toBe('Default: Anthropic: Claude Haiku 5.5');
  });

  // The catalogue needs no key, so the picker is the real one before the user
  // has pasted theirs. What it must not do is suggest that the key is fine.
  it('in use without a key: the catalogue is there, and the missing key is still named', async () => {
    await render();

    expect(q('active-provider-name')?.textContent).toContain('OpenRouter');
    expect(q('provider-not-ready-openrouter')?.textContent).toContain('no API key is set');
    const note = q('models-note-openrouter')?.textContent ?? '';
    expect(note).toContain("OpenRouter's");
    expect(note).toMatch(/account/);
    expect(q('model-fix-openrouter')!.querySelector('input')!.placeholder).toBe('Default: Anthropic: Claude Haiku 5.5');
    expect(q('model-pyramidize-openrouter')!.querySelector('input')!.placeholder).toBe('Default: Anthropic: Claude Sonnet 5.5');
  });

  it('searches the catalogue as you type', async () => {
    await render({ key: { is_set: true, source: 'keyring' } });
    const input = q('model-pyramidize-openrouter')!.querySelector('input')!;
    input.value = 'gpt luna';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(listed()).toEqual(['OpenAI: GPT-6 Luna']);
    document.querySelector<HTMLElement>('.cdk-overlay-container [role="option"]')!.click();
    fixture.detectChanges();
    expect(component.modelFor('openrouter', 'pyramidize')).toBe('openai/gpt-6-luna');
  });

  it('does not save a search the user gave up on', async () => {
    await render({ key: { is_set: true, source: 'keyring' } });
    const input = q('model-fix-openrouter')!.querySelector('input')!;
    input.value = 'gpt lu';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    input.dispatchEvent(new FocusEvent('blur'));
    fixture.detectChanges();

    expect(component.modelFor('openrouter', 'fix')).toBe('');
    expect(input.value).toBe('');
  });

  it('says Fix asks the default Haiku not to reason, and offers effort', async () => {
    await render({ key: { is_set: true, source: 'keyring' } });

    expect(q('fix-fast-note')?.textContent).toContain('Anthropic: Claude Haiku 5.5');
    expect(q('effort-fix-openrouter')).not.toBeNull();
    expect(q('effort-note')?.textContent).toMatch(/reasoning/);
  });
});

// #112: loadSettings used to answer a failed read with built-in defaults, and
// Save then wrote those over the user's real settings.
describe('SettingsComponent when the settings cannot be read', () => {
  let wailsMock: ReturnType<typeof createWailsMock>;
  let fixture: ComponentFixture<SettingsComponent>;
  let el: HTMLElement;

  // Zoneless: a plain field set from a promise does not mark the view.
  const settle = async () => {
    for (let i = 0; i < 3; i++) {
      fixture.debugElement.injector.get(ChangeDetectorRef).markForCheck();
      fixture.detectChanges();
      await fixture.whenStable();
      await new Promise(r => setTimeout(r));
    }
  };
  const click = (testid: string) =>
    el.querySelector<HTMLButtonElement>(`[data-testid="${testid}"] button`)!.click();

  beforeEach(async () => {
    wailsMock = createWailsMock();
    wailsMock.getKeyStatus.mockResolvedValue({ ...defaultKeyStatus });
    await TestBed.configureTestingModule({
      imports: [SettingsComponent],
      providers: [
        { provide: WailsService, useValue: wailsMock },
        { provide: ActivatedRoute, useValue: makeActivatedRoute() },
      ],
    }).compileComponents();
    fixture = TestBed.createComponent(SettingsComponent);
    el = fixture.nativeElement;
  });

  it('says so and offers no form, so nothing can be saved over them', async () => {
    wailsMock.loadSettings.mockRejectedValue(new Error('bridge gone'));
    await settle();

    const error = el.querySelector('[data-testid="settings-load-error"]');
    expect(error?.textContent).toContain('could not read your settings');
    expect(error?.textContent).toContain('bridge gone');
    expect(el.querySelector('[data-testid="save-btn"]')).toBeNull();
    expect(el.querySelector('kl-tabs')).toBeNull();
    expect(wailsMock.saveSettings).not.toHaveBeenCalled();
  });

  it('shows the form once Try again gets through', async () => {
    wailsMock.loadSettings.mockRejectedValueOnce(new Error('bridge gone'));
    wailsMock.loadSettings.mockResolvedValue({ ...defaultSettings, log_level: 'debug' });
    await settle();
    click('settings-reload-btn');
    await settle();

    expect(el.querySelector('[data-testid="settings-load-error"]')).toBeNull();
    expect(el.querySelector('kl-tabs')).toBeTruthy();
    expect(fixture.componentInstance.settings?.log_level).toBe('debug');
  });

  it('drops the old form when a reset worked but the result cannot be read', async () => {
    wailsMock.loadSettings.mockResolvedValueOnce({ ...defaultSettings, log_level: 'debug' });
    await settle();
    wailsMock.loadSettings.mockRejectedValue(new Error('bridge gone'));
    await fixture.componentInstance.resetToDefaults();
    await settle();

    expect(wailsMock.resetSettings).toHaveBeenCalled();
    const error = el.querySelector('[data-testid="settings-load-error"]')!.textContent;
    expect(error).toContain('were reset');
    expect(error).not.toContain('not touched');
    // Saving the form from before would undo the reset.
    expect(el.querySelector('[data-testid="save-btn"]')).toBeNull();
  });
});
