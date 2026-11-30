const HomePage = {
    emits: ['join-game', 'host-game'],

    template: `
        <div class="home-page">
            <div class="shape-mark" aria-hidden="true"><i></i><i></i><i></i></div>
            <h1 class="main-title">Quiz with friends.</h1>
            <p class="subtitle">Got a game code? Jump in and answer together with everyone, each on your own screen.</p>
            <div class="action-buttons">
                <button class="btn btn-primary" @click="$emit('join-game')">Join a game</button>
                <button class="btn-tertiary" @click="$emit('host-game')">or host your own</button>
            </div>
        </div>
    `
};

window.HomePage = HomePage;
