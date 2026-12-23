import * as updates from '../../bindings/devices/internal/update';
import { run } from './store.svelte';

export const restart = $state({ busy: false });

// Quits the app and starts the downloaded version.
export async function restartToUpdate() {
  restart.busy = true;
  await run(async () => {
    try {
      await updates.Service.Restart();
    } catch (err) {
      // On success the app quits, so the button only comes back after an error.
      restart.busy = false;
      throw err;
    }
  });
}
