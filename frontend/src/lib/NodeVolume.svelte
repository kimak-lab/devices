<script lang="ts">
  // The volume of an output (sink) or input (source).
  import * as audio from '../../bindings/devices/internal/audio';
  import VolumeControl from './VolumeControl.svelte';

  let { kind, node: n }: { kind: 'sink' | 'source'; node: audio.Node } = $props();

  const svc = audio.Service;
</script>

<VolumeControl
  volume={n.volume}
  mute={n.mute}
  label={n.description}
  mic={kind === 'source'}
  onvolume={(v) => (kind === 'sink' ? svc.SetSinkVolume(n.name, v) : svc.SetSourceVolume(n.name, v))}
  onmute={(m) => (kind === 'sink' ? svc.SetSinkMute(n.name, m) : svc.SetSourceMute(n.name, m))}
/>
