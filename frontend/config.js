// Deployment config. Loaded before the app in index-modular.html.
//
// Local development (localhost / 127.0.0.1): QUIZ_API_URL stays unset, so the
// app talks to the backend on 127.0.0.1:8080.
//
// Anywhere else (quiz.chinmaya.fyi, *.vercel.app, ...): point at the backend's
// WebSocket base URL (no trailing slash, no /playws suffix). Vercel cannot
// proxy WebSockets, so the browser connects to the backend directly. The
// backend must list the page's origin in ALLOWED_ORIGINS.
(function () {
    var host = window.location.hostname;
    var isLocal = host === 'localhost' || host === '127.0.0.1' || host === '';
    if (!isLocal) {
        window.QUIZ_API_URL = 'wss://api.chinmaya.fyi';
    }
})();
