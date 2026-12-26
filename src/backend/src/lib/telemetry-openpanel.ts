import type { OpenPanelMessage, OpenPanelProperties } from './openpanel';
import type { IngestEvent } from './telemetry-ingest';

// Desktop clients send PostHog-format events; the ingest route sanitizes them
// in that shape (released clients keep working) and this module translates the
// result into OpenPanel messages.

const MAX_TEXT_LENGTH = 4_000;

// OpenPanel's own names, so its screen and error views work on desktop data.
const OPENPANEL_EVENT_NAMES: Readonly<Record<string, string>> = {
  $pageview: 'screen_view',
  $exception: 'exception',
};

// Node's os.type() spellings (what the hosts send) to the names people read.
const OS_NAMES: Readonly<Record<string, string>> = {
  Darwin: 'macOS',
  Linux: 'Linux',
  Windows_NT: 'Windows',
};

function textValue(value: unknown) {
  const text = typeof value === 'string' ? value : JSON.stringify(value);
  return text.length > MAX_TEXT_LENGTH ? text.slice(0, MAX_TEXT_LENGTH) : text;
}

function propertyValue(value: unknown) {
  return typeof value === 'number' || typeof value === 'boolean' ? value : textValue(value);
}

function firstExceptionEntry(properties: Record<string, unknown>) {
  const list = properties.$exception_list;
  const entry = Array.isArray(list) ? list[0] : undefined;
  return typeof entry === 'object' && entry !== null ? (entry as Record<string, unknown>) : undefined;
}

// The Go host sends `message` and `frames`; older hosts sent PostHog's
// `$exception_list`. Both become the same flat, searchable properties.
function exceptionProperties(properties: Record<string, unknown>): OpenPanelProperties {
  const entry = firstExceptionEntry(properties);
  const stack = entry?.stacktrace as { frames?: unknown } | undefined;
  const message = properties.message ?? entry?.value;
  const frames = properties.frames ?? stack?.frames;
  return {
    ...(entry?.type != null ? { exception_type: textValue(entry.type) } : {}),
    ...(message != null ? { message: textValue(message) } : {}),
    ...(frames != null ? { frames: textValue(frames) } : {}),
  };
}

export function toOpenPanelMessage(event: IngestEvent): OpenPanelMessage {
  const source = event.properties;
  const properties: OpenPanelProperties = {};
  for (const [key, value] of Object.entries(source)) {
    if (key.startsWith('$') || value == null) continue;
    properties[key] = propertyValue(value);
  }
  if (typeof source.$session_id === 'string') properties.session_id = source.$session_id;
  if (event.event === '$exception') Object.assign(properties, exceptionProperties(source));
  if (event.event === '$pageview') {
    properties.__path = `/${String(source.view)}`;
    properties.__title = String(source.view);
  }
  // A device override marks the message as an app event, not a server event,
  // so OpenPanel builds sessions and flows for each install.
  properties.__device = 'desktop';
  properties.__deviceId = event.distinct_id;
  const osName = typeof source.os_type === 'string' ? OS_NAMES[source.os_type] ?? source.os_type : undefined;
  if (osName) properties.__os = osName;
  if (typeof source.os_release === 'string') properties.__osVersion = source.os_release;
  // Desktop events stay location-free, as they always were.
  properties.__geo = false;
  if (event.timestamp) properties.__timestamp = event.timestamp;
  return {
    type: 'track',
    payload: {
      name: OPENPANEL_EVENT_NAMES[event.event] ?? event.event,
      profileId: event.distinct_id,
      properties,
    },
  };
}
