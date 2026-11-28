// Deployment config. Loaded before the app in index-modular.html.
//
// Leave QUIZ_API_URL unset for local development: the app then talks to the
// backend on 127.0.0.1:8080 (or the page's own origin when not on localhost).
//
// For production, point it at the backend's WebSocket base URL (no trailing
// slash, no /playws suffix). Vercel cannot proxy WebSockets, so the browser
// connects to the backend directly.
if (window.location.hostname === 'quiz.chinmaya.fyi') {
    window.QUIZ_API_URL = 'wss://api.chinmaya.fyi';
}
