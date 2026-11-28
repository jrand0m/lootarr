export interface RenderedPage { status: number; path: string; head: string; html: string }
export function fill(shell: string, page: RenderedPage): string;
