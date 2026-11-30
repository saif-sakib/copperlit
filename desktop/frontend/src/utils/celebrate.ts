import type { SolveCelebration } from '../types';
import { getSharedAudioContext } from './format';

const MILESTONE_TOTALS = new Set([1, 5, 10, 25, 50, 100, 150, 200, 250, 300, 500, 1000]);

const STANDARD_HEADLINES = [
  'Accepted! Nicely done!',
  'Problem Crushed!',
  'Boom — Solved!',
  'Clean AC! Keep rolling!',
  'Another one down!',
  'Brilliant Solve!',
];

const HIGH_RATED_HEADLINES = [
  'Masterclass Solve!',
  'Beast Mode — AC!',
  'Huge Solve!',
];

const GOAL_HEADLINES = [
  'Daily Goal Crushed!',
  'Target Locked In!',
  'Daily Quota Complete!',
];

export function isGrandCelebration(data: SolveCelebration): boolean {
  return (
    data.goalJustMet ||
    data.problems.length > 1 ||
    data.problems.some((p) => p.rating >= 1900) ||
    MILESTONE_TOTALS.has(data.solvedAllTime)
  );
}

export function pickCelebrationCopy(
  data: SolveCelebration,
  seed: number,
): { icon: string; headline: string; subtitle: string; grand: boolean } {
  const grand = isGrandCelebration(data);
  const pick = (list: string[]) => list[Math.abs(seed) % list.length];
  const streakBit = data.currentStreak > 1 ? ` · ${data.currentStreak}-day streak!` : ' — pace locked in!';

  if (data.goalJustMet) {
    return {
      icon: '🏆',
      headline: pick(GOAL_HEADLINES),
      subtitle: `${data.solvedToday}/${data.goalDay} solved today${streakBit}`,
      grand,
    };
  }

  if (MILESTONE_TOTALS.has(data.solvedAllTime)) {
    return {
      icon: data.solvedAllTime >= 50 ? '🏆' : '🌟',
      headline: data.solvedAllTime === 1 ? 'First Problem Solved!' : `${data.solvedAllTime} Problems Solved!`,
      subtitle:
        data.solvedAllTime === 1
          ? 'The first of many — awesome start!'
          : 'Milestone unlocked. Keep building momentum!',
      grand,
    };
  }

  if (data.problems.length > 1) {
    return {
      icon: '🎉',
      headline: `${data.problems.length} Problems Solved!`,
      subtitle: 'Fresh ACs synced — unstoppable momentum!',
      grand,
    };
  }

  const maxRating = Math.max(0, ...data.problems.map((p) => p.rating || 0));
  if (maxRating >= 1900) {
    return {
      icon: '⚡',
      headline: pick(HIGH_RATED_HEADLINES),
      subtitle: `Cracked a ${maxRating}-rated problem!`,
      grand,
    };
  }

  const subtitle =
    data.minutesSaved && data.minutesSaved > 0
      ? `+${data.minutesSaved}m focused work logged.`
      : data.currentStreak > 1
        ? `${data.currentStreak}-day solve streak rolling!`
        : 'Momentum builds one AC at a time.';

  return {
    icon: '🎉',
    headline: pick(STANDARD_HEADLINES),
    subtitle,
    grand,
  };
}

function scheduleTone(
  ac: AudioContext,
  freq: number,
  offsetSec: number,
  durationSec: number,
  peakGain: number,
  type: OscillatorType,
) {
  const osc = ac.createOscillator();
  const gain = ac.createGain();
  osc.type = type;
  osc.frequency.setValueAtTime(freq, ac.currentTime + offsetSec);
  osc.connect(gain);
  gain.connect(ac.destination);

  const start = ac.currentTime + offsetSec;
  const attackEnd = start + 0.012;
  const end = start + durationSec;

  gain.gain.setValueAtTime(0.0001, start);
  gain.gain.exponentialRampToValueAtTime(Math.max(0.0002, peakGain), attackEnd);
  gain.gain.exponentialRampToValueAtTime(0.0001, end);

  osc.start(start);
  osc.stop(end + 0.02);
}

export type SoundCue = 'start' | 'pause' | 'reset' | 'save' | 'status' | 'task' | 'sync';

function runWithAudio(enabled: boolean, fn: (ac: AudioContext) => void): void {
  if (!enabled) return;
  const ac = getSharedAudioContext();
  if (!ac) return;

  const invoke = () => {
    try {
      fn(ac);
    } catch {
      // ignore synthesis errors
    }
  };

  try {
    if (ac.state === 'suspended') {
      void ac.resume().then(invoke).catch(() => {});
    } else {
      invoke();
    }
  } catch {
    // ignore
  }
}

export function playSolveFanfare(enabled: boolean, grand = false): void {
  runWithAudio(enabled, (ac) => {
    if (grand) {
      // Ascending C major 7th arpeggio into warm C-major victory chord + sparkle bell
      scheduleTone(ac, 523.25, 0.0, 0.18, 0.15, 'triangle'); // C5
      scheduleTone(ac, 659.25, 0.08, 0.18, 0.15, 'triangle'); // E5
      scheduleTone(ac, 783.99, 0.16, 0.18, 0.16, 'triangle'); // G5
      scheduleTone(ac, 987.77, 0.24, 0.2, 0.16, 'triangle'); // B5

      scheduleTone(ac, 261.63, 0.34, 0.82, 0.1, 'sine'); // C4 warmth
      scheduleTone(ac, 392.0, 0.34, 0.82, 0.09, 'sine'); // G4 warmth
      scheduleTone(ac, 1046.5, 0.34, 0.9, 0.21, 'triangle'); // C6 lead
      scheduleTone(ac, 1318.51, 0.36, 0.86, 0.1, 'sine'); // E6 shimmer
      scheduleTone(ac, 1567.98, 0.38, 0.88, 0.08, 'sine'); // G6 shimmer
      scheduleTone(ac, 2093.0, 0.48, 0.72, 0.045, 'sine'); // C7 sparkle
    } else {
      // Crisp uplifting C5 -> E5 -> G5 -> C6 victory fanfare
      scheduleTone(ac, 523.25, 0.0, 0.24, 0.16, 'triangle'); // C5
      scheduleTone(ac, 659.25, 0.09, 0.24, 0.16, 'triangle'); // E5
      scheduleTone(ac, 783.99, 0.18, 0.26, 0.17, 'triangle'); // G5
      scheduleTone(ac, 1046.5, 0.28, 0.58, 0.21, 'triangle'); // C6
      scheduleTone(ac, 1318.51, 0.31, 0.5, 0.08, 'sine'); // E6 harmonic
      scheduleTone(ac, 1567.98, 0.35, 0.52, 0.06, 'sine'); // G6 harmonic
    }
  });
}

export function playOvertimeChime(enabled: boolean): void {
  runWithAudio(enabled, (ac) => {
    // Cool, resonant dual-phrase E-major bell chime (~1.25s)
    scheduleTone(ac, 329.63, 0.0, 0.5, 0.11, 'sine'); // E4 warmth
    scheduleTone(ac, 659.25, 0.0, 0.34, 0.18, 'triangle'); // E5
    scheduleTone(ac, 830.61, 0.11, 0.34, 0.18, 'triangle'); // G#5
    scheduleTone(ac, 987.77, 0.22, 0.38, 0.19, 'triangle'); // B5
    scheduleTone(ac, 1318.51, 0.25, 0.36, 0.08, 'sine'); // E6 shimmer

    scheduleTone(ac, 659.25, 0.56, 0.66, 0.11, 'sine'); // E5 bell body
    scheduleTone(ac, 987.77, 0.56, 0.66, 0.18, 'triangle'); // B5 bell chord
    scheduleTone(ac, 1318.51, 0.56, 0.66, 0.11, 'sine'); // E6 bell shimmer
  });
}

const CUE_NOTES: Record<SoundCue, [number, number, number, number, OscillatorType][]> = {
  start: [
    [659.25, 0.0, 0.11, 0.11, 'sine'],
    [880.0, 0.07, 0.16, 0.12, 'sine'],
  ],
  pause: [
    [880.0, 0.0, 0.11, 0.1, 'sine'],
    [659.25, 0.07, 0.16, 0.1, 'sine'],
  ],
  reset: [
    [587.33, 0.0, 0.09, 0.085, 'sine'],
    [493.88, 0.06, 0.12, 0.085, 'sine'],
  ],
  save: [
    [783.99, 0.0, 0.13, 0.12, 'triangle'],
    [1046.5, 0.09, 0.22, 0.13, 'sine'],
  ],
  status: [
    [739.99, 0.0, 0.095, 0.085, 'sine'],
  ],
  task: [
    [880.0, 0.0, 0.12, 0.12, 'triangle'],
    [1174.66, 0.08, 0.22, 0.13, 'sine'],
  ],
  sync: [
    [587.33, 0.0, 0.11, 0.095, 'sine'],
    [880.0, 0.08, 0.2, 0.1, 'sine'],
  ],
};

export function playSoundCue(enabled: boolean, cue: SoundCue): void {
  const notes = CUE_NOTES[cue];
  runWithAudio(enabled, (ac) => {
    for (const [freq, offset, dur, gain, wave] of notes) {
      scheduleTone(ac, freq, offset, dur, gain, wave);
    }
  });
}
