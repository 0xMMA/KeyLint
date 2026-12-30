import type { ComponentFixture } from '@angular/core/testing';

/**
 * Renders, lets everything that is already under way finish, and renders again.
 *
 * `whenStable()` alone does not wait for a component's own promises: the app is
 * zoneless, so it resolves after a fixed few microtasks, and a test that relies
 * on that passes or fails by how many `await`s the component happens to contain
 * (#56). A macrotask comes after all of them, however many there are, as long
 * as the mocks answer at once.
 */
export async function settle(fixture: ComponentFixture<unknown>): Promise<void> {
  fixture.detectChanges();
  await new Promise(resolve => setTimeout(resolve));
  await fixture.whenStable();
  fixture.detectChanges();
}
