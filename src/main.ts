// Where Keston ID is comes from the server (/config.json) before anything
// signs in: load it, then start the app.
import { loadConfig } from './lib/config'
// Counts time on Social today, for the take-a-break card.
import './lib/screenTime'

void loadConfig().then(() => import('./app'))
