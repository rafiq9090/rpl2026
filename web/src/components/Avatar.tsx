import { useState } from 'react';
import { mediaUrl } from '../lib/api';

interface AvatarProps {
  src?: string;
  name: string;
  size?: number;
  className?: string;
}

export function Avatar({ src, name, size = 40, className = '' }: AvatarProps) {
  const [failed, setFailed] = useState(false);
  const initials = name
    .split(/\s+/)
    .slice(0, 2)
    .map((w) => w[0]?.toUpperCase() || '')
    .join('');

  if (!src || failed) {
    return (
      <div
        style={{ width: size, height: size }}
        className={`flex shrink-0 items-center justify-center rounded-full bg-slate-200 text-xs font-bold text-slate-600 ${className}`}
      >
        {initials || '?'}
      </div>
    );
  }

  return (
    <img
      src={mediaUrl(src)}
      alt={name}
      width={size}
      height={size}
      loading="lazy"
      onError={() => setFailed(true)}
      style={{ width: size, height: size }}
      className={`shrink-0 rounded-full object-cover bg-slate-100 ${className}`}
    />
  );
}
