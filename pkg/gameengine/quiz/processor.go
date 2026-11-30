package quiz

import (
	"context"
	"fmt"
	log "log/slog"
	"sync"
	"time"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
	"github.com/chinmayb/quizz-us/pkg/data"
)

// Declare the global variable
var GameRegistry = GameRegistryObj{
	games: make(map[string]*Game),
}

type GameProcessor interface {
	Process(context.Context) error
}

type GamePro struct {
	Code string
}

type GameStatus int

const (
	GameStatusNotStarted GameStatus = iota
	GameStatusInProgress
	GameStatusFinished
)

type GameSettings struct {
	Categories       []string
	QuestionDuration time.Duration
	TargetScore      int32
	// MultipleChoice restricts the game to questions that have options.
	MultipleChoice bool
}

// maxFreeTextAttempts caps wrong guesses per player per question in free-text
// games, so the per-answer feedback can't be used to brute-force the answer.
// Multiple-choice games allow a single attempt.
const maxFreeTextAttempts = 7

// questionDuration returns the per-question answer window, falling back to the
// default when the settings leave it unset.
func (g *Game) questionDuration() time.Duration {
	if g.Settings.QuestionDuration > 0 {
		return g.Settings.QuestionDuration
	}
	return defaultGameSettings().QuestionDuration
}

// maxAttempts is how many wrong answers a player may submit per question.
func (g *Game) maxAttempts() int {
	if g.Settings.MultipleChoice {
		return 1
	}
	return maxFreeTextAttempts
}

func defaultGameSettings() GameSettings {
	return GameSettings{
		QuestionDuration: 30 * time.Second,
		TargetScore:      10,
	}
}

// playersMap for id and player
type PlayersMap map[string]*PlayerObj

// GameRegistry is a map with a read-write lock that contains games queues
type GameRegistryObj struct {
	mu sync.RWMutex
	// TODO add per game level locking inside this
	games map[string]*Game
}

func GetGame(code string) (*Game, bool) {
	GameRegistry.mu.RLock()
	defer GameRegistry.mu.RUnlock()

	game, exists := GameRegistry.games[code]
	return game, exists
}

// get all the players for the current game with code
func GetAllPlayers(code string) (PlayersMap, error) {
	GameRegistry.mu.RLock()
	defer GameRegistry.mu.RUnlock()

	game, exists := GameRegistry.games[code]
	if !exists {
		return nil, fmt.Errorf("game not found")
	}
	return game.players, nil
}

// ResultChannels returns a lock-protected snapshot of every connected player's
// Result channel for a game. Snapshotting under the registry lock avoids racing
// with concurrent channel swaps performed during a player rejoin.
func ResultChannels(code string) []chan *pb.GamePlay {
	GameRegistry.mu.RLock()
	defer GameRegistry.mu.RUnlock()

	game, exists := GameRegistry.games[code]
	if !exists {
		return nil
	}

	channels := make([]chan *pb.GamePlay, 0, len(game.players))
	for _, p := range game.players {
		if p != nil && p.Result != nil {
			channels = append(channels, p.Result)
		}
	}
	return channels
}

// GetPlayer get player by ID for a running game
func GetPlayer(code string, playerID string) (*PlayerObj, error) {
	GameRegistry.mu.RLock()
	defer GameRegistry.mu.RUnlock()

	g, exists := GameRegistry.games[code]
	if !exists {
		return nil, fmt.Errorf("game not found")
	}

	playerChan, exists := g.players[playerID]
	if !exists {
		return nil, fmt.Errorf("player not found")
	}
	return playerChan, nil
}

func RemoveGame(gameID string) {
	GameRegistry.mu.Lock()
	defer GameRegistry.mu.Unlock()

	if game, ok := GameRegistry.games[gameID]; ok {
		if game.cancelFn != nil {
			game.cancelFn()
		}
	}
	delete(GameRegistry.games, gameID)
}

func RemovePlayerFromRegistry(gameID string, playerID string) {
	GameRegistry.mu.Lock()
	defer GameRegistry.mu.Unlock()

	game, ok := GameRegistry.games[gameID]
	if !ok {
		return
	}
	delete(game.players, playerID)
}

func DisconnectPlayer(gameID string, playerID string) {
	var cancelFn context.CancelFunc

	GameRegistry.mu.Lock()
	game, ok := GameRegistry.games[gameID]
	if !ok {
		GameRegistry.mu.Unlock()
		return
	}
	p, ok := game.players[playerID]
	if !ok {
		GameRegistry.mu.Unlock()
		return
	}
	p.Player.Status = pb.PlayerStatus_DISCONNECTED
	cancelFn = p.cancelCtx
	GameRegistry.mu.Unlock()

	if cancelFn != nil {
		cancelFn()
	}
}

func updatePlayerScore(gameID string, playerID string, score int32) {
	GameRegistry.mu.Lock()
	defer GameRegistry.mu.Unlock()

	game, ok := GameRegistry.games[gameID]
	if !ok {
		return
	}
	if p, ok := game.players[playerID]; ok {
		p.Player.Score = score
	}
}

// allConnectedDone reports whether every connected player in the game satisfies
// done. Disconnected players never block the game. It is false when nobody is
// connected, so an empty game doesn't skip through questions.
func allConnectedDone(code string, done func(playerID string) bool) bool {
	GameRegistry.mu.RLock()
	defer GameRegistry.mu.RUnlock()

	game, ok := GameRegistry.games[code]
	if !ok {
		return false
	}
	connected := 0
	for id, p := range game.players {
		if p == nil || p.Player.Status == pb.PlayerStatus_DISCONNECTED {
			continue
		}
		connected++
		if !done(id) {
			return false
		}
	}
	return connected > 0
}

// incrementPlayerScore adds a point to the registry's player and returns the
// new score. The player object that arrives with an answer is only a stub
// carrying the ID, so the score must be changed on the registry copy.
func incrementPlayerScore(gameID string, playerID string) (int32, bool) {
	GameRegistry.mu.Lock()
	defer GameRegistry.mu.Unlock()

	game, ok := GameRegistry.games[gameID]
	if !ok {
		return 0, false
	}
	p, ok := game.players[playerID]
	if !ok {
		return 0, false
	}
	p.Player.Score++
	return p.Player.Score, true
}

func AddPlayerToRegistry(gameID string, playerObj *PlayerObj) {
	if playerObj == nil {
		return
	}
	GameRegistry.mu.Lock()
	defer GameRegistry.mu.Unlock()

	if game, ok := GameRegistry.games[gameID]; ok {
		game.players[playerObj.Player.Id] = playerObj
	}
}

// MaxPlayers caps how many players a single game accepts.
const MaxPlayers = 25

// ErrGameFull is returned when a game already has MaxPlayers players.
var ErrGameFull = fmt.Errorf("game is full (max %d players)", MaxPlayers)

// AddPlayerIfRoom registers a new player unless the game is full. The check and
// the insert share one lock so concurrent joins can't overshoot the cap.
func AddPlayerIfRoom(gameID string, playerObj *PlayerObj) error {
	if playerObj == nil {
		return nil
	}
	GameRegistry.mu.Lock()
	defer GameRegistry.mu.Unlock()

	game, ok := GameRegistry.games[gameID]
	if !ok {
		return fmt.Errorf("game not found")
	}
	if len(game.players) >= MaxPlayers {
		return ErrGameFull
	}
	game.players[playerObj.Player.Id] = playerObj
	return nil
}

func AddGame(gameID string, processor *Game) (exists bool) {
	GameRegistry.mu.Lock()
	defer GameRegistry.mu.Unlock()

	if processor == nil {
		return !exists
	}

	// nothing to do if already exists
	if _, ok := GameRegistry.games[gameID]; ok {
		return true
	}

	log.Debug("initializing game: ", "code", gameID)
	GameRegistry.games[gameID] = processor
	return false
}

// PlayerObj player obj
type PlayerObj struct {
	Player            *pb.Player
	QuestionForPlayer chan *data.QuizData
	Result            chan *pb.GamePlay
	AnswerFromPlayer  *data.QuizData
	cancelCtx         context.CancelFunc
}

func (p *PlayerObj) SetCancelFunc(fn context.CancelFunc) {
	p.cancelCtx = fn
}

func NewGameProcessor(gameChan chan GamePro, ansChan chan PlayerObj) *Game {
	areAllAnsweredRight := make(chan bool, 1)
	players := make(map[string]*PlayerObj)

	gp := gameProcessor{
		BeginGame:           gameChan,
		AnswerChan:          ansChan,
		areAllAnsweredRight: areAllAnsweredRight,
	}
	return &Game{
		GamePro:   gp,
		players:   players,
		Code:      "",
		Status:    GameStatusNotStarted,
		Settings:  defaultGameSettings(),
		StartTime: time.Time{},
		cancelFn:  nil,
	}
}

type Game struct {
	GamePro      gameProcessor
	players      PlayersMap
	Code         string
	HostID       string
	Status       GameStatus
	Settings     GameSettings
	StartTime    time.Time
	cancelFn     context.CancelFunc
	lastQuestion *data.QuizData
	lastQMu      sync.RWMutex
}

func (g *Game) SetCancelFn(fn context.CancelFunc) {
	g.cancelFn = fn
}

func (g *Game) markStarted(now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	g.Status = GameStatusInProgress
	g.StartTime = now
}

func (g *Game) markFinished() {
	g.Status = GameStatusFinished
}

type gameProcessor struct {
	AnswerChan          chan PlayerObj
	areAllAnsweredRight chan bool
	IsGameEnded         chan bool
	BeginGame           chan GamePro
}

func (g *Game) Process(ctx context.Context) error {
	log.Debug("Game about to begin", "code", g.Code)
	for {
		select {
		// TODO crashes needs to be handled from a reconciler if a game is running & stuck for a while
		case gameObj := <-g.GamePro.BeginGame:
			// check code and verify
			if p, ok := GetGame(gameObj.Code); !ok {
				return fmt.Errorf("no playing registry found")
			} else {
				log.Info("Processor", "object", p)
			}
			g.markStarted(time.Now())
			if err := g.Play(ctx, gameObj.Code); err != nil {
				log.Error("game stopped with an error", "code", gameObj.Code, "error", err)
			}

		case <-ctx.Done():
			log.Info("context done in game processor")
			return nil
		}
	}
}

// reachedTargetScore reports whether score has hit the game's target. A
// non-positive target never ends the game.
func reachedTargetScore(score, target int32) bool {
	return target > 0 && score >= target
}

// Play runs the question loop, drawing questions from the game's categories.
func (g *Game) Play(ctx context.Context, code string) error {
	return g.play(ctx, code, newQuizEnginerFor(g.Settings.Categories, g.Settings.MultipleChoice))
}

func (g *Game) play(ctx context.Context, code string, quizengine QuizEnginer) error {
	dur := g.questionDuration()
	timer := time.NewTimer(dur)
	defer timer.Stop()
	// deadline is when answers to the current question stop being accepted.
	// It is enforced server-side, independent of any client countdown.
	deadline := time.Now().Add(dur)
	answeredCorrectly := make(map[string]bool)
	// wrongAttempts counts wrong answers per player for the current question.
	wrongAttempts := make(map[string]int)
	// resetWindow restarts the answer window for a freshly broadcast question.
	resetWindow := func() {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(dur)
		deadline = time.Now().Add(dur)
		// Drop an "everyone answered" signal left over from the previous question.
		select {
		case <-g.GamePro.areAllAnsweredRight:
		default:
		}
	}
	// advanceIfEveryoneDone moves on early once each connected player has
	// answered correctly or used up their attempts, instead of waiting for the
	// timer.
	advanceIfEveryoneDone := func() {
		if allConnectedDone(code, func(id string) bool {
			return answeredCorrectly[id] || wrongAttempts[id] >= g.maxAttempts()
		}) {
			select {
			case g.GamePro.areAllAnsweredRight <- true:
			default:
			}
		}
	}
	time.Sleep(1 * time.Second)
	log.Debug("Begining game")

	currentQuestion, err := broadCastQuestion(ctx, code, quizengine)
	if err != nil {
		return err
	}
	resetWindow()

	for {
		select {
		case <-timer.C:
			log.Info("sending the next question")
			currentQuestion, err = g.revealThenNextQuestion(ctx, code, currentQuestion, quizengine)
			if err != nil {
				return err
			}
			answeredCorrectly = make(map[string]bool)
			wrongAttempts = make(map[string]int)
			resetWindow()

		case playerobj := <-g.GamePro.AnswerChan:
			ans := playerobj.AnswerFromPlayer
			pid := playerobj.Player.Id
			log.Info("received", "answer", ans, "player", pid)
			// Ignore answers to a question that is no longer current.
			if currentQuestion == nil || ans == nil || ans.Id != currentQuestion.Id {
				continue
			}
			if time.Now().After(deadline) {
				continue // answer window closed; enforced server-side
			}
			if _, err := GetPlayer(code, pid); err != nil {
				continue // only registered players may answer
			}
			if wrongAttempts[pid] >= g.maxAttempts() {
				continue // out of attempts for this question
			}
			correct := quizengine.ValidateAnswer(ctx, ans)
			// Tell the player right away so the outcome is shown.
			sendAnswerFeedback(code, pid, ans, correct)
			if !correct {
				log.Info("Wrong answer", "player", pid)
				wrongAttempts[pid]++
				advanceIfEveryoneDone()
				continue
			}
			if answeredCorrectly[pid] {
				continue // already scored for this question
			}
			log.Info("Right answer from player", "player", pid)
			score, _ := incrementPlayerScore(g.Code, pid)
			answeredCorrectly[pid] = true
			if reachedTargetScore(score, g.Settings.TargetScore) {
				// The first player to reach the target wins; the GAME_OVER
				// summary carries the final scores, so skip the scoreboard update.
				log.Info("Target score reached, ending game", "player", pid, "score", score)
				return broadCastResult(ctx, code)
			}
			broadCastScores(code)
			advanceIfEveryoneDone()

		case <-g.GamePro.areAllAnsweredRight:
			currentQuestion, err = g.revealThenNextQuestion(ctx, code, currentQuestion, quizengine)
			if err != nil {
				return err
			}
			answeredCorrectly = make(map[string]bool)
			wrongAttempts = make(map[string]int)
			resetWindow()

		case <-g.GamePro.IsGameEnded:
			if err := broadCastResult(ctx, code); err != nil {
				return err
			}

		case <-ctx.Done():
			log.Info("context done")
			return nil
		}
	}
}

// revealPause is how long players see the correct answer before the next
// question is sent. A variable so tests can shorten it.
var revealPause = 4 * time.Second

// revealThenNextQuestion shows the answer to the current question, waits
// revealPause so players can read it, then broadcasts the next question.
func (g *Game) revealThenNextQuestion(ctx context.Context, code string, current *data.QuizData, q QuizEnginer) (*data.QuizData, error) {
	broadCastAnswerReveal(ctx, code, current)
	select {
	case <-time.After(revealPause):
	case <-ctx.Done():
		return current, nil
	}
	return broadCastQuestion(ctx, code, q)
}

func broadCastQuestion(ctx context.Context, code string, q QuizEnginer) (*data.QuizData, error) {
	players, _ := GetAllPlayers(code)
	quizdata, errs := q.ProduceQuestions(ctx, nil)
	var question *data.QuizData
	select {
	case question = <-quizdata:
	case err := <-errs:
		return nil, fmt.Errorf("error in play %v", err)
	}
	if game, ok := GetGame(code); ok {
		game.lastQMu.Lock()
		game.lastQuestion = question
		game.lastQMu.Unlock()
	}
	for _, player := range players {
		p := player
		if p.Player.Status == pb.PlayerStatus_DISCONNECTED {
			continue
		}
		go func(pl *PlayerObj) {
			log.Debug("sending question to", "player", pl.Player.Id)
			pl.QuestionForPlayer <- question
		}(p)
	}
	return question, nil
}

func GetLastQuestion(gameID string) *data.QuizData {
	game, ok := GetGame(gameID)
	if !ok {
		return nil
	}
	game.lastQMu.RLock()
	defer game.lastQMu.RUnlock()
	return game.lastQuestion
}

func RejoinPlayer(gameID string, playerID string, newQ chan *data.QuizData, newResult chan *pb.GamePlay, newCancel context.CancelFunc) (*data.QuizData, bool) {
	GameRegistry.mu.Lock()
	game, ok := GameRegistry.games[gameID]
	if !ok {
		GameRegistry.mu.Unlock()
		return nil, false
	}
	p, ok := game.players[playerID]
	if !ok {
		GameRegistry.mu.Unlock()
		return nil, false
	}
	if p.cancelCtx != nil {
		p.cancelCtx()
	}
	p.QuestionForPlayer = newQ
	p.Result = newResult
	p.cancelCtx = newCancel
	p.Player.Status = pb.PlayerStatus_PLAYING
	GameRegistry.mu.Unlock()

	lastQ := GetLastQuestion(gameID)
	return lastQ, true
}

func broadCastAnswerReveal(_ context.Context, code string, question *data.QuizData) {
	players, _ := GetAllPlayers(code)
	reveal := &pb.GamePlay{
		Cmd: &pb.GamePlay_Command{Command: &pb.GamePlayCommand{
			Id:            question.Id,
			CorrectAnswer: question.Answer,
		}},
	}
	for _, player := range players {
		p := player
		if p.Player.Status == pb.PlayerStatus_DISCONNECTED {
			continue
		}
		go func(pl *PlayerObj) {
			pl.Result <- reveal
		}(p)
	}
}

// sendAnswerFeedback tells one player whether their answer was right.
func sendAnswerFeedback(code, playerID string, ans *data.QuizData, correct bool) {
	player, err := GetPlayer(code, playerID)
	if err != nil || player == nil || player.Result == nil {
		return
	}
	ch := player.Result
	msg := &pb.GamePlay{
		Id:   playerID,
		Code: code,
		Cmd: &pb.GamePlay_Command{Command: &pb.GamePlayCommand{
			Id:           ans.Id,
			PlayerAnswer: ans.Answer,
			Correct:      correct,
		}},
	}
	go func() {
		select {
		case ch <- msg:
		case <-time.After(2 * time.Second):
		}
	}()
}

// broadCastScores sends every player the current scoreboard.
func broadCastScores(code string) {
	players, _ := GetAllPlayers(code)
	list := make([]*pb.Player, 0, len(players))
	for _, p := range players {
		list = append(list, &pb.Player{Id: p.Player.Id, Name: p.Player.Name, Score: p.Player.Score})
	}
	msg := &pb.GamePlay{
		Cmd: &pb.GamePlay_Summary{Summary: &pb.GameSummary{
			Players: list,
			Status:  pb.GamePlayStatus_ON_GOING,
		}},
	}
	for _, player := range players {
		if player.Player.Status == pb.PlayerStatus_DISCONNECTED {
			continue
		}
		ch := player.Result
		go func() {
			select {
			case ch <- msg:
			case <-time.After(2 * time.Second):
			}
		}()
	}
}

func broadCastResult(_ context.Context, code string) error {
	players, _ := GetAllPlayers(code)

	if game, ok := GetGame(code); ok {
		game.markFinished()
	}

	playerList := make([]*pb.Player, 0, len(players))
	for _, p := range players {
		playerList = append(playerList, &pb.Player{
			Id:    p.Player.Id,
			Name:  p.Player.Name,
			Score: p.Player.Score,
		})
	}

	result := &pb.GamePlay{
		Cmd: &pb.GamePlay_Summary{Summary: &pb.GameSummary{
			Players: playerList,
			Status:  pb.GamePlayStatus_GAME_OVER,
		}},
	}

	for _, player := range players {
		p := player
		go func(pl *PlayerObj) {
			pl.Result <- result
		}(p)
	}
	return nil
}
