import type * as network from '../../bindings/devices/internal/network';
import { t } from './i18n.svelte';

export function signal(strength: number): string {
  if (strength >= 65) return t('Strong signal');
  if (strength >= 40) return t('Fair signal');
  return t('Weak signal');
}

export function speed(mbps: number): string {
  return mbps >= 1000 ? `${mbps / 1000} Gbps` : `${mbps} Mbps`;
}

export function status(d: network.Device): string {
  switch (d.state) {
    case 'connected':
      return t('Connected');
    case 'connecting':
      return t('Connecting…');
    case 'disconnecting':
      return t('Disconnecting…');
    case 'unavailable':
      return d.kind === 'ethernet' ? t('Cable unplugged') : t('Unavailable');
    case 'unmanaged':
      return t('Not managed by NetworkManager');
    case 'failed':
      return t('Connection failed');
    default:
      return t('Not connected');
  }
}

// Formats a transfer rate in bits per second, the unit used for link speeds.
export function rate(bytesPerSecond: number): string {
  const kbps = (bytesPerSecond * 8) / 1000;
  if (kbps < 999.5) return `${Math.round(kbps)} Kbps`;
  if (kbps < 999_950) return `${(kbps / 1000).toFixed(1)} Mbps`;
  return `${(kbps / 1_000_000).toFixed(2)} Gbps`;
}
