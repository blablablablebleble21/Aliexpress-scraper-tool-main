export function parseTopics(value: string): string[] {
  const seen = new Set<string>();
  return value
    .split(/[,\n]+/)
    .map((topic) => topic.trim().replace(/\s+/g, " "))
    .filter((topic) => {
      const key = topic.toLocaleLowerCase();
      if (!topic || seen.has(key)) return false;
      seen.add(key);
      return true;
    });
}

