import { CompletionItem } from '../../types';

/** Characters that make up the word a suggestion replaces: facet names, attributes and values. */
const WORD_CHAR = /[a-zA-Z0-9_.@-]/;

/** Text ending in a facet and colon, optionally inside a group: `service:` or `service:(a OR `. */
const AFTER_FACET = /[\w@.-]+:\s*(\([^)]*)?$/;

/**
 * Works out the logs query after picking a suggestion: the word around the cursor is
 * replaced by the suggestion, and the cursor goes after it.
 *
 * Service, source and level values carry their facet name (`service:go-greeting`) only
 * when it is not already typed, so picking `go-greeting` after `service:` gives
 * `service:go-greeting`, not `service:service:go-greeting`.
 */
export function applyLogsSuggestion(
  query: string,
  cursor: number,
  item: CompletionItem
): { query: string; cursor: number } {
  let start = cursor;
  let end = cursor;
  while (start > 0 && WORD_CHAR.test(query[start - 1])) {
    start--;
  }
  while (end < query.length && WORD_CHAR.test(query[end])) {
    end++;
  }

  let insert = item.insertText || item.label;
  const isFacetValue = item.kind === 'logs_service' || item.kind === 'logs_source' || item.kind === 'logs_level';
  if (isFacetValue && !AFTER_FACET.test(query.substring(0, start))) {
    insert = `${item.kind!.replace('logs_', '')}:${insert}`;
  }

  return {
    query: query.substring(0, start) + insert + query.substring(end),
    cursor: start + insert.length,
  };
}
