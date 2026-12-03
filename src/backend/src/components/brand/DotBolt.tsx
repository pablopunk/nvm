import { dotBolt, smallDotBolt } from './dot-bolt';

/** Nevermind's bolt. The small one is for sizes below 16 px, as BrandBolt in src/native/internal/design. */
export default function DotBolt({ small = false, className }: { small?: boolean; className?: string }) {
  const bolt = small ? smallDotBolt : dotBolt;
  return (
    <svg className={className} viewBox={`0 0 ${bolt.box} ${bolt.box}`} fill="currentColor" aria-hidden="true">
      <path d={bolt.path} />
    </svg>
  );
}
