// The files of bench/, read at build time. Vite reads them, so a new file of a version comes in by itself.
// The pattern leaves out the folder results/community/.
import measures from '../../bench/measures.json'
import { benchOf } from './bench.mjs'

export const bench = benchOf(measures, import.meta.glob('../../bench/results/*.json', { eager: true, import: 'default' }))
