import { dotBolt, smallDotBolt } from '../dot-bolt.mjs';
import { newId } from './icon.mjs';
import { lineBolt } from './line-bolt.mjs';

function presetBolt(name, bolt) {
  const [first] = bolt.dots;
  return {
    id: newId(),
    name,
    box: bolt.box,
    grid: { pitch: 3, slant: -2, x: first.x, y: first.y },
    dots: bolt.dots.map(function copyDot(dot) {
      return { ...dot };
    }),
  };
}

export function presetIcons() {
  return [
    presetBolt('Dot bolt', dotBolt),
    presetBolt('Dot bolt (small)', smallDotBolt),
    presetBolt('Line bolt', lineBolt(32)),
    presetBolt('Line bolt (small)', lineBolt(26)),
  ];
}
