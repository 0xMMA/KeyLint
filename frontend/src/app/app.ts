import { Component, ChangeDetectionStrategy } from '@angular/core';
import { RouterOutlet } from '@angular/router';
import { CdkTrapFocus } from '@angular/cdk/a11y';

@Component({
  selector: 'app-root',
  standalone: true,
  imports: [RouterOutlet],
  // Keyboard focus wraps inside the page. KeyLint is one webview with no
  // native controls; since Wails v3.0, a Tab out of the page hands focus to
  // the native window frame (upstream #3783), where keys reach no page handler
  // until the next Tab. Up to beta.25 WebView2 wrapped by itself, and this
  // keeps that. Guarded by e2e/focus-wrap.spec.ts.
  hostDirectives: [CdkTrapFocus],
  changeDetection: ChangeDetectionStrategy.Eager,
  template: `<router-outlet />`,
})
export class App {}
