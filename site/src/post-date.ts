/** The date of a post in the format of a language. The frontmatter has a day and no hour, which is a day in UTC. */
export function postDate(date: Date, lang: string) {
  return {
    day: date.toISOString().slice(0, 10),
    text: new Intl.DateTimeFormat(lang, { dateStyle: 'long', timeZone: 'UTC' }).format(date),
  }
}
