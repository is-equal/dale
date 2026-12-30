// What the simulator shows, from the frames of src/simulator.json. Nothing here decides what a task does.

/** The second that a case shows before a person runs it. dale writes its first line after the second 0. */
export const restSecond = 1

/** The milliseconds between two frames. The first case then takes 4 s, and a motion that starts alone must end in 5 s (WCAG 2.2.2). */
export const stepTime = 170

/**
 * A moment of a side. Only dale has the screens, and only its first case has the one of the opening.
 * @typedef {{ state: string, free: number, screen?: string[], narrow?: string[], opening?: string[] }} Frame
 */

/**
 * What one tool does in a case. A side that stopped has short, the memory that it needs more, in place of seconds.
 * @typedef {{ frames: Frame[], seconds?: number, stopped?: boolean, short?: number }} Side
 * @typedef {{ dale: Side, make: Side }} Case
 */

/**
 * Where each task of one side is in a frame. A side that ended, or that stopped, stays in its last frame.
 * @param {Side} side
 * @param {{ name: string }[]} tasks
 * @param {number} step
 */
export function placesAt(side, tasks, step) {
  const last = side.frames.length - 1
  const { state, free, screen = [], narrow = [] } = side.frames[Math.min(step, last)]
  /** @param {string} letter */
  const inState = (letter) => tasks.filter((_, index) => state[index] === letter).map(({ name }) => name)
  const isLast = step >= last
  return {
    waiting: inState('W'),
    running: inState('R'),
    done: inState('D'),
    short: Math.max(0, -free),
    phase: !isLast ? 'running' : side.stopped ? 'stopped' : 'ended',
    screen,
    narrow,
  }
}

/** @param {Case} sides */
export function lastStep({ dale, make }) {
  return Math.max(dale.frames.length, make.frames.length) - 1
}

/**
 * Who ends a case first, with the numbers for its text. kind is "dale", "make", or "stopped" when make does not fit.
 * @param {Case} sides
 */
export function resultOf({ dale, make }) {
  const numbers = {
    dale: dale.seconds,
    make: make.seconds,
    daleMost: mostTogether(dale),
    makeMost: mostTogether(make),
    makeFree: Math.min(...make.frames.map(({ free }) => free)),
  }
  if (dale.seconds === undefined) throw new Error('simulator: there is no text for a case where the tasks of dale do not fit')
  if (make.seconds === undefined) return { kind: 'stopped', short: make.short, ...numbers }
  if (dale.seconds === make.seconds) throw new Error('simulator: there is no text for a case where dale and make end together')
  return { kind: dale.seconds < make.seconds ? 'dale' : 'make', by: Math.abs(dale.seconds - make.seconds), ...numbers }
}

/** @param {Side} side */
function mostTogether({ frames }) {
  return Math.max(...frames.map(({ state }) => state.split('R').length - 1))
}

/**
 * The rows that the longest screen needs in a window with this number of columns.
 * @param {Case[]} cases
 * @param {'screen' | 'narrow'} form
 * @param {number} columns
 */
export function mostRows(cases, form, columns) {
  /** @param {string[]} [lines] */
  const rows = (lines = []) => lines.reduce((sum, line) => sum + Math.ceil([...line].length / columns), 0)
  return Math.max(...cases.flatMap(({ dale }) => dale.frames.map((frame) => rows(frame[form]))))
}

/**
 * Puts the values in a text such as "{by} s". A number takes the form of the language, and its unit stays on the same line.
 * @param {string} text
 * @param {Record<string, number | undefined>} values
 * @param {string} language
 */
export function fill(text, values, language) {
  return text.replace(/\} (?=(s|GB)\b)/g, '}\u00a0').replace(/\{(\w+)\}/g, (_, name) => {
    const value = values[name]
    if (value === undefined) throw new Error(`simulator: no value for {${name}}`)
    return value.toLocaleString(language)
  })
}
