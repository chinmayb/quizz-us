const HomePage = {
    emits: ['join-game', 'host-game'],

    template: `
        <div class="home-page">
            <div class="shape-mark" aria-hidden="true"><i></i><i></i><i></i></div>
            <h1 class="main-title">Quiz with friends.</h1>
            <p class="subtitle">Host a room, share the code, and everyone answers together on their own screen.</p>
            <div class="action-buttons">
                <button class="btn btn-host" @click="$emit('host-game')">Host</button>
                <button class="btn btn-join" @click="$emit('join-game')">Join</button>
            </div>
        </div>
    `
};

window.HomePage = HomePage;
