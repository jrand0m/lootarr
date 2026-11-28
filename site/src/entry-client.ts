import { hydrate } from 'svelte';
import '../../ui/src/lib/tokens/tokens.css';
import '../../ui/src/lib/tokens/base.css';
import './site.css';
import Root from './Root.svelte';
import { pageLoaders } from './pages';

const path = document.body.dataset.page ?? '/';
const { default: page } = await (pageLoaders[path] ?? pageLoaders['/404/'])();
hydrate(Root, { target: document.getElementById('app')!, props: { path, page } });
