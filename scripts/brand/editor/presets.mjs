import { dotBolt, smallDotBolt } from '../dot-bolt.mjs';
import { newId } from './icon.mjs';

function presetBolt(name, bolt) {
  const [first] = bolt.dots;
  return {
    id: newId(),
    name,
    box: bolt.box,
    grid: { pitch: 3, slant: -1.941, x: first.x, y: first.y },
    dots: bolt.dots.map(function copyDot(dot) {
      return { ...dot };
    }),
  };
}

export function presetIcons() {
  return [
    presetBolt('Dot bolt', dotBolt),
    presetBolt('Dot bolt (small)', smallDotBolt),
  ];
}
