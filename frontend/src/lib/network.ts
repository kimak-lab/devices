import type * as network from '../../bindings/devices/internal/network';

export function signal(strength: number): string {
  if (strength >= 65) return 'Strong signal';
  if (strength >= 40) return 'Fair signal';
  return 'Weak signal';
}

export function speed(mbps: number): string {
  return mbps >= 1000 ? `${mbps / 1000} Gbps` : `${mbps} Mbps`;
}

export function status(d: network.Device): string {
  switch (d.state) {
    case 'connected':
      return 'Connected';
    case 'connecting':
      return 'Connecting…';
    case 'disconnecting':
      return 'Disconnecting…';
    case 'unavailable':
      return d.kind === 'ethernet' ? 'Cable unplugged' : 'Unavailable';
    case 'unmanaged':
      return 'Not managed by NetworkManager';
    case 'failed':
      return 'Connection failed';
    default:
      return 'Not connected';
  }
}

// Formats a transfer rate in bits per second, the unit used for link speeds.
export function rate(bytesPerSecond: number): string {
  const kbps = (bytesPerSecond * 8) / 1000;
  if (kbps < 999.5) return `${Math.round(kbps)} Kbps`;
  if (kbps < 999_950) return `${(kbps / 1000).toFixed(1)} Mbps`;
  return `${(kbps / 1_000_000).toFixed(2)} Gbps`;
}
