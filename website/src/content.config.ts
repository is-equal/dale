import { docsLoader, i18nLoader } from '@astrojs/starlight/loaders'
import { docsSchema, i18nSchema } from '@astrojs/starlight/schema'
import { defineCollection } from 'astro:content'
import { z } from 'astro/zod'
import { findAnswer } from './components/exercise-answer.mjs'

// The data of src/components/Exercise.astro.
const exercise = z
  .strictObject({
    question: z.string(),
    before: z.string().optional(),
    start: z.string().optional(),
    after: z.string().optional(),
    placeholder: z.string().optional(),
    hint: z.string(),
    solution: z.string(),
    answers: z.array(
      z.strictObject({
        match: z.string().refine(isRegularExpression, 'is not a valid regular expression'),
        right: z.boolean().optional(),
        output: z.string().optional(),
        explain: z.string(),
      }),
    ),
  })
  .refine(({ answers, solution }) => isRight(answers, solution), 'the solution is not one of the right answers')
  .refine(({ answers, start = '' }) => !isRight(answers, start), 'the exercise starts with a right answer')

export const collections = {
  docs: defineCollection({
    loader: docsLoader(),
    schema: docsSchema({
      extend: z.object({
        // The file of ../examples that scripts/examples.mjs writes from the page.
        example: z.string().optional(),
        exercise: exercise.optional(),
        // The day of a post of the blog: 2026-12-23
        date: z.date().optional(),
        // How to write a word, one line of dale each. Only in the English page.
        forms: z.array(z.string()).nonempty().optional(),
        // What a word accepts and refuses, in the language of the page.
        rules: z.array(z.string()).nonempty().optional(),
        // Other names that a reader types in the search.
        aliases: z.array(z.string()).nonempty().optional(),
      }),
    }),
  }),
  i18n: defineCollection({ loader: i18nLoader(), schema: i18nSchema() }),
}

function isRight(answers: { match: string; right?: boolean }[], text: string) {
  return answers[findAnswer(answers.map(({ match }) => match), text)]?.right === true
}

function isRegularExpression(text: string) {
  try {
    return Boolean(new RegExp(text))
  } catch {
    return false
  }
}
