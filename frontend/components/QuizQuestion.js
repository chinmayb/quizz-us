// QuizQuestion Component
window.QuizQuestion = {
  props: {
    question: {
      type: Object,
      required: true
    },
    questionNumber: {
      type: Number,
      default: 1
    },
    totalQuestions: {
      type: Number,
      default: null
    },
    userAnswer: {
      type: String,
      default: ''
    },
    isSubmitted: {
      type: Boolean,
      default: false
    },
    showResult: {
      type: Boolean,
      default: false
    },
    isCorrect: {
      type: Boolean,
      default: false
    },
    // Wrong answers this player already tried on the current question
    wrongAnswers: {
      type: Array,
      default: () => []
    },
    // Outcome of the player's latest attempt, before the reveal: '', 'wrong' or 'correct'
    attemptResult: {
      type: String,
      default: ''
    }
  },
  
  emits: ['update:userAnswer', 'submit-answer'],

  data() {
    return {
      imageFailed: false
    };
  },

  watch: {
    'question.id'() {
      // Reset image error state whenever a new question arrives
      this.imageFailed = false;
    }
  },

  template: `
    <div class="quiz-card">
      <!-- Header -->
      <div class="quiz-card__header">
        <span class="quiz-card__badge">Q{{ questionNumber }}</span>
        <span v-if="totalQuestions" class="quiz-card__progress">
          Question {{ questionNumber }} of {{ totalQuestions }}
        </span>
      </div>

      <!-- Media / Image area: only shown when the question has a working image -->
      <div v-if="imageUrl && !imageFailed" class="quiz-card__media">
        <img
          :src="imageUrl"
          :alt="'Question ' + questionNumber + ' image'"
          class="quiz-card__image"
          @error="imageFailed = true"
        />
      </div>

      <!-- Question text -->
      <h2 class="quiz-card__question">{{ questionText }}</h2>

      <!-- Answer area -->
      <div class="quiz-card__answer">
        <!-- Multiple choice -->
        <div v-if="hasOptions" class="quiz-card__options" role="radiogroup" aria-label="Answer choices">
          <button
            v-for="opt in options"
            :key="opt"
            type="button"
            role="radio"
            :aria-checked="userAnswer === opt"
            :class="optionClass(opt)"
            :disabled="isSubmitted || wrongAnswers.includes(opt)"
            @click="$emit('update:userAnswer', opt)"
          >
            {{ opt }}
          </button>
          <button
            @click="handleSubmit"
            class="quiz-card__submit"
            :disabled="!canSubmit"
          >
            {{ submitButtonText }}
          </button>
        </div>

        <!-- Free text -->
        <template v-else>
          <label for="answer-input" class="quiz-card__label">Your answer</label>
          <div class="quiz-card__input-row">
            <input
              type="text"
              id="answer-input"
              :value="userAnswer"
              @input="$emit('update:userAnswer', $event.target.value)"
              @keyup.enter="handleSubmit"
              placeholder="Type your answer…"
              class="quiz-card__input"
              :disabled="isSubmitted"
              autocomplete="off"
            />
            <button
              @click="handleSubmit"
              class="quiz-card__submit"
              :disabled="!canSubmit"
            >
              {{ submitButtonText }}
            </button>
          </div>
        </template>

        <!-- Immediate feedback on the latest attempt (before the answer is revealed) -->
        <div v-if="!showResult && attemptResult" :class="['quiz-card__result', attemptResult === 'correct' ? 'is-correct' : 'is-incorrect']">
          <span class="quiz-card__result-icon">{{ attemptResult === 'correct' ? '🎉' : '❌' }}</span>
          <span class="quiz-card__result-text">{{ attemptMessage }}</span>
        </div>

        <!-- Result feedback -->
        <transition name="result-fade">
          <div v-if="showResult" :class="['quiz-card__result', resultClass]">
            <span class="quiz-card__result-icon">{{ resultIcon }}</span>
            <span class="quiz-card__result-text">{{ resultMessage }}</span>
          </div>
        </transition>

        <p v-if="showResult" class="quiz-card__next-hint">Next question coming up…</p>
      </div>
    </div>
  `,

  computed: {
    questionText() {
      return this.question.question || this.question.text || '';
    },

    imageUrl() {
      return this.question.image || this.question.imageSrc || this.question.image_src || '';
    },

    options() {
      return Array.isArray(this.question.options) ? this.question.options : [];
    },

    hasOptions() {
      return this.options.length > 0;
    },

    canSubmit() {
      return this.userAnswer.trim().length > 0 && !this.isSubmitted;
    },

    submitButtonText() {
      return this.isSubmitted ? '✓ Submitted' : 'Submit';
    },

    attemptMessage() {
      if (this.attemptResult === 'correct') return 'Correct! Waiting for the answer reveal…';
      const last = this.wrongAnswers[this.wrongAnswers.length - 1];
      if (this.hasOptions) return last ? `"${last}" is not right. No second attempt.` : 'Not right. No second attempt.';
      return last ? `"${last}" is not right. Try again!` : 'Not right. Try again!';
    },

    resultMessage() {
      if (!this.showResult) return '';
      const correctAnswer = this.question.correctAnswer || this.question.answer;
      if (this.isCorrect) return correctAnswer ? `Correct! The answer is ${correctAnswer}` : 'Correct!';
      if (!this.userAnswer.trim() && this.wrongAnswers.length === 0) return correctAnswer ? `Time's up. The answer is ${correctAnswer}` : "Time's up";
      return correctAnswer ? `The correct answer is: ${correctAnswer}` : 'Incorrect';
    },

    resultIcon() {
      return this.isCorrect ? '🎉' : '❌';
    },

    resultClass() {
      if (!this.showResult) return '';
      return this.isCorrect ? 'is-correct' : 'is-incorrect';
    }
  },
  
  methods: {
    optionClass(opt) {
      const correct = this.question.correctAnswer || '';
      const isRight = this.showResult && correct && opt.toLowerCase() === correct.toLowerCase();
      return [
        'quiz-card__option',
        {
          'is-selected': this.userAnswer === opt,
          'is-correct': isRight,
          'is-wrong': this.wrongAnswers.includes(opt) || (this.showResult && this.userAnswer === opt && !isRight)
        }
      ];
    },

    handleSubmit() {
      if (this.canSubmit) {
        this.$emit('submit-answer');
      }
    }
  }
};
