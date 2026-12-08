// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Data contracts of the Telegram HTML widgets. Each widget renders a whole
// page body from one of these objects: no shell, drawer, store or event stream.
import type { MediaKind } from '../lib/tokens';
import type { Variant } from '../lib/components/organisms/VariantPicker/VariantPicker.svelte';
import type { QueueAction, QueueCardData } from '../lib/components/molecules/QueueCard/QueueCard.svelte';

/** The variant picker in Telegram: pick the release that replaces a download. */
export interface VariantPickerWidgetData {
  /** The download being replaced. */
  subject: {
    title: string;
    kind: MediaKind;
    subtitle?: string;
    /** "2160p WEB-DL, stalled at 81%". */
    current?: string;
  };
  title?: string;
  cap?: string;
  variants: Variant[];
  defaultId?: string;
  /** When the default is picked; the server picks it then even if the page never posts. */
  autoAcceptAt?: Date | string | number;
  /** Render time (ms). */
  now: number;
  /** POST target; receives `variant` and `action` (pick | cancel). */
  formAction: string;
}

/** Actions a Telegram queue card posts. Kill and both replaces are confirmed by the server. */
export type QueueWidgetAction = Extract<QueueAction, 'pause' | 'resume' | 'replace' | 'replace-lower' | 'kill'>;

/** The queue list in Telegram: the queue as compact cards with plain form actions. */
export interface QueueListWidgetData {
  title?: string;
  downloads: QueueCardData[];
  /** Render time (ms). */
  now: number;
  /** POST target; receives `id` and `action`. */
  formAction: string;
  /** Actions offered on every unfinished card; default all. */
  actions?: QueueWidgetAction[];
}

/** One run of text in a bot message: plain, bold, italic, code or a link. */
export interface ChatSpan {
  text: string;
  style?: 'bold' | 'italic' | 'code' | 'link';
  /** Link target (https only), for style "link". */
  url?: string;
}

/** One inline button: a press (`data`) or a page to open (`url`). */
export interface ChatButton {
  label: string;
  /** What a press sends back to the bot. */
  data?: string;
  url?: string;
}

/** A bot message exactly as the conversation produces it. */
export interface ChatMessage {
  lines: ChatSpan[][];
  buttons?: ChatButton[][];
  /** The message's one picture; its lines become the caption. */
  photo?: { source?: string; keep?: boolean };
}

/** The chat platform's limits a message is designed against. */
export interface ChatLimits {
  /** Characters (UTF-16 units) of a message's text. */
  text: number;
  /** Characters of a picture's caption. */
  caption: number;
  rowButtons: number;
  buttons: number;
  /** Bytes of one button's data. */
  dataBytes: number;
}

/** A set of marks: emoji, or plain character art. */
export type ChatFamily = 'emoji' | 'text';

/** A golden message the bot's tests write: one sample of one message type in one family. */
export interface ChatFixture {
  type: string;
  sample: string;
  family: ChatFamily;
  /** What the sample shows, in the owner's words. */
  title: string;
  /** Built to go over a limit, so the preview flags it. */
  breach: boolean;
  limits: ChatLimits;
  message: ChatMessage;
  /** Name and kind of the picture, read from the lines when the message has one. */
  picture?: { title: string; kind: MediaKind };
}

/** A bot message as the chat shows it: an optional picture with the lines as its caption, then the keyboard. */
export interface ChatViewData {
  /** Picture of the item (poster, cover); absent for text messages. */
  photo?: { title: string; kind: MediaKind; src?: string | null };
  lines: ChatSpan[][];
  buttons: ChatButton[][];
}
