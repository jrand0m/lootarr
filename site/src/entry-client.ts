import { hydrate } from 'svelte';
import '../../ui/src/lib/tokens/tokens.css';
import '../../ui/src/lib/tokens/base.css';
import './site.css';
import Root from './Root.svelte';

hydrate(Root, { target: document.getElementById('app')!, props: { path: document.body.dataset.page ?? '/' } });
