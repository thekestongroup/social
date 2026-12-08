// Where Keston ID is comes from the server (/config.json) before anything
// signs in: load it, then start the app.
import { loadConfig } from './lib/config'

void loadConfig().then(() => import('./app'))
