<template>
  <Teleport to="body">
    <div class="modal-backdrop" @click.self="$emit('close')">
      <div
        ref="modalRef"
        class="modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="feedback-title"
        @keydown.esc="$emit('close')"
      >
        <div class="modal__header">
          <h2 id="feedback-title" class="modal__title">Send feedback</h2>
          <button class="modal__close btn btn--ghost btn--icon" aria-label="Close" @click="$emit('close')">
            <X :size="16" />
          </button>
        </div>

        <form class="modal__body" @submit.prevent="submit">
          <!-- Success -->
          <div v-if="reference" class="feedback__banner feedback__banner--ok" role="status">
            <CheckCircle :size="15" class="feedback__banner-icon" />
            <p class="text-body-sm">Report received. Reference <strong class="feedback__ref">{{ reference }}</strong>.</p>
          </div>

          <!-- Category -->
          <div class="field">
            <span id="feedback-category-label" class="field__label">Category</span>
            <div class="feedback__chips" role="radiogroup" aria-labelledby="feedback-category-label">
              <button
                v-for="opt in feedbackCategories"
                :key="opt.value"
                type="button"
                role="radio"
                class="feedback__chip"
                :class="{ 'feedback__chip--active': category === opt.value }"
                :aria-checked="category === opt.value"
                @click="category = opt.value"
              >
                {{ opt.label }}
              </button>
            </div>
          </div>

          <!-- Message -->
          <div class="field">
            <div class="feedback__warning" role="note">
              <AlertTriangle :size="14" class="feedback__banner-icon" />
              <p class="text-body-sm">Do not include bank account numbers, balances, transaction payees, passwords, or file paths.</p>
            </div>
            <label class="field__label" for="feedback-message">Message</label>
            <textarea
              id="feedback-message"
              v-model="message"
              class="field__input feedback__textarea"
              :maxlength="FEEDBACK_MAX_MESSAGE"
              rows="5"
              required
              placeholder="What happened, or what would you like to see?"
            />
            <p class="field__hint feedback__count" aria-live="polite">{{ messageLength }} / {{ FEEDBACK_MAX_MESSAGE }}</p>
          </div>

          <!-- Diagnostics -->
          <div class="field">
            <div class="feedback__diag-row">
              <label class="feedback__check">
                <input v-model="includeDiagnostics" type="checkbox" />
                <span class="text-body-sm">Include basic app diagnostics</span>
              </label>
              <button
                type="button"
                class="btn btn--ghost btn--sm"
                :aria-expanded="previewOpen"
                aria-controls="feedback-preview"
                @click="togglePreview"
              >
                <Eye :size="14" />
                {{ previewOpen ? 'Hide JSON' : 'Preview exact JSON' }}
              </button>
            </div>
            <div v-if="previewOpen" id="feedback-preview">
              <p v-if="previewLoading" class="field__hint">Loading diagnostics…</p>
              <p v-else-if="previewError" class="field__hint">{{ previewError }}</p>
              <pre v-else-if="previewJson" class="feedback__pre">{{ previewJson }}</pre>
              <p class="field__hint">
                {{ includeDiagnostics ? 'This exact JSON will be attached.' : 'Nothing is attached unless you tick the box.' }}
              </p>
            </div>
            <div class="feedback__never">
              <p class="feedback__never-title">Never included</p>
              <ul class="feedback__never-list">
                <li>Your .kino file path</li>
                <li>Home directory or Proton Drive email</li>
                <li>Accounts and balances</li>
                <li>Transactions and payees</li>
                <li>Categories and budgets</li>
                <li>OFX or CSV files</li>
                <li>Raw import errors</li>
              </ul>
            </div>
          </div>

          <!-- Email -->
          <div class="field">
            <label class="field__label" for="feedback-email">
              Your email <span class="field__optional">(optional, used only to reply about this report)</span>
            </label>
            <input
              id="feedback-email"
              v-model="email"
              class="field__input"
              type="email"
              maxlength="254"
              autocomplete="email"
              placeholder="you@example.com"
            />
          </div>

          <p v-if="error" class="modal__error" role="alert">{{ error }}</p>
          <p v-if="notice" class="field__hint" role="status">{{ notice }}</p>
          <p v-if="!configured" class="field__hint feedback__unconfigured">
            Sending is not available in this build. Copy report and Open email draft still work.
          </p>

          <div class="modal__footer feedback__footer">
            <p class="feedback__notice">
              Sent privately to George Builds triage via HTTPS. Optional email is used solely to reply about this
              report and is not used for marketing. By submitting feedback, you allow us to use your suggestions to
              fix bugs and improve Kino.
            </p>
            <div class="feedback__actions">
              <button type="button" class="btn btn--ghost btn--sm" @click="copyReport">
                <Copy :size="14" />
                Copy report
              </button>
              <button type="button" class="btn btn--ghost btn--sm" @click="openEmailDraft">
                <Mail :size="14" />
                Open email draft
              </button>
              <button v-if="configured" type="submit" class="btn btn--primary btn--sm" :disabled="!canSend">
                <Loader2 v-if="sending" :size="14" class="spin" />
                <Send v-else :size="14" />
                Send
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { X, CheckCircle, AlertTriangle, Eye, Copy, Mail, Send, Loader2 } from 'lucide-vue-next'
import { useFocusTrap } from './useFocusTrap'
import {
  FEEDBACK_MAX_MESSAGE,
  feedbackCategories,
  useFeedbackForm,
  type FeedbackApi,
} from './useFeedbackForm'
import { IsFeedbackConfigured, CollectFeedbackDiagnostics, SubmitFeedback } from '../../../bindings/kino/app'
import { Browser, Clipboard, System } from '@wailsio/runtime'
import { FeedbackSubmission } from '../../../bindings/kino/internal/models/models'

const props = defineProps<{ theme: string; routeName: string; api?: FeedbackApi }>()
defineEmits<{ close: [] }>()

const wailsApi: FeedbackApi = {
  isConfigured: () => IsFeedbackConfigured(),
  collect: (theme, routeName) => CollectFeedbackDiagnostics(theme, routeName),
  submit: req => SubmitFeedback(new FeedbackSubmission(req)),
  copyText: async text => {
    if (System.IsDesktop()) {
      try {
        await Clipboard.SetText(text)
        return true
      } catch {
        // Try the web clipboard if the native write failed.
      }
    }
    if (typeof navigator !== 'undefined' && navigator.clipboard) {
      await navigator.clipboard.writeText(text)
      return true
    }
    return false
  },
  openUrl: url => Browser.OpenURL(url),
}

const modalRef = ref<HTMLElement | null>(null)
useFocusTrap(modalRef)

const {
  category, message, email, includeDiagnostics, configured,
  previewOpen, previewJson, previewError, previewLoading,
  sending, error, reference, notice, messageLength, canSend,
  init, togglePreview, submit, copyReport, openEmailDraft,
} = useFeedbackForm(props.api ?? wailsApi, () => ({ theme: props.theme, routeName: props.routeName }))

onMounted(init)
</script>

<style scoped>
/* ── Backdrop ── */
.modal-backdrop {
  position: fixed; inset: 0; z-index: 200;
  background: rgba(0,0,0,0.5);
  backdrop-filter: blur(4px);
  display: flex; align-items: center; justify-content: center;
  padding: var(--space-4);
  animation: fade-in var(--duration-base) var(--ease-out);
}

@keyframes fade-in { from { opacity: 0 } to { opacity: 1 } }

/* ── Modal shell ── */
.modal {
  background: var(--color-surface-1);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  width: 100%; max-width: 520px;
  max-height: calc(100vh - var(--space-8));
  overflow-y: auto;
  box-shadow: 0 24px 64px rgba(0,0,0,0.3);
  animation: slide-up var(--duration-base) var(--ease-out);
}

@keyframes slide-up {
  from { opacity: 0; transform: translateY(12px) }
  to   { opacity: 1; transform: translateY(0) }
}

.modal__header {
  display: flex; align-items: center; justify-content: space-between;
  padding: var(--space-5) var(--space-5) 0;
}

.modal__title {
  font: var(--text-heading);
  color: var(--color-text-primary);
  font-size: 17px;
}

.btn--icon {
  width: 32px; height: 32px; padding: 0;
  display: flex; align-items: center; justify-content: center;
}

.modal__body {
  padding: var(--space-5);
  display: flex; flex-direction: column; gap: var(--space-4);
}

/* ── Fields ── */
.field { display: flex; flex-direction: column; gap: var(--space-2); }

.field__label {
  font-size: 12px; font-weight: 600; letter-spacing: 0.04em;
  color: var(--color-text-secondary); text-transform: uppercase;
}

.field__optional { font-weight: 400; text-transform: none; letter-spacing: 0; }

.field__input {
  height: 38px;
  padding: 0 var(--space-3);
  background: var(--color-surface-2);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
  color: var(--color-text-primary);
  font: var(--text-body);
  outline: none;
  transition: border-color var(--duration-fast) var(--ease-out),
              box-shadow   var(--duration-fast) var(--ease-out);
  width: 100%;
  box-sizing: border-box;
}

.field__input:focus {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 3px rgba(26,138,97,0.2);
}

.field__hint {
  font: var(--text-body-sm);
  color: var(--color-text-tertiary);
  margin: 0;
}

.modal__error {
  background: rgba(220,38,38,0.08);
  border: 1px solid rgba(220,38,38,0.25);
  border-radius: var(--radius-md);
  padding: var(--space-3);
  font: var(--text-body-sm);
  color: var(--color-expense);
}

.modal__footer {
  display: flex; justify-content: flex-end; gap: var(--space-3);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border);
  margin-top: var(--space-2);
}

/* ── Feedback specifics ── */
.feedback__chips { display: flex; flex-wrap: wrap; gap: var(--space-2); }

.feedback__chip {
  padding: var(--space-1) var(--space-3);
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius-full);
  background: var(--color-surface-2);
  color: var(--color-text-secondary);
  font: var(--text-body-sm);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-out),
              color var(--duration-fast) var(--ease-out),
              border-color var(--duration-fast) var(--ease-out);
}

.feedback__chip:hover { color: var(--color-text-primary); }

.feedback__chip--active {
  background: var(--color-primary);
  border-color: var(--color-primary);
  color: #fff;
}

.feedback__warning,
.feedback__banner {
  display: flex; align-items: flex-start; gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-md);
  color: var(--color-text-primary);
}

.feedback__warning {
  background: rgba(217,119,6,0.10);
  border: 1px solid rgba(217,119,6,0.35);
}

.feedback__warning .feedback__banner-icon { color: var(--color-warning); }

.feedback__banner--ok {
  background: rgba(22,163,74,0.10);
  border: 1px solid rgba(22,163,74,0.30);
}

.feedback__banner--ok .feedback__banner-icon { color: var(--color-income); }

.feedback__banner-icon { flex-shrink: 0; margin-top: 2px; }

.feedback__ref { font-family: var(--font-mono, monospace); user-select: all; }

.feedback__textarea {
  height: auto;
  min-height: 110px;
  padding: var(--space-2) var(--space-3);
  resize: vertical;
  line-height: 1.5;
}

.feedback__count { align-self: flex-end; }

.feedback__diag-row {
  display: flex; align-items: center; justify-content: space-between; gap: var(--space-3);
}

.feedback__check {
  display: flex; align-items: center; gap: var(--space-2);
  color: var(--color-text-primary);
  cursor: pointer;
}

.feedback__check input { accent-color: var(--color-primary); }

.feedback__pre {
  margin: 0;
  padding: var(--space-3);
  max-height: 220px;
  overflow: auto;
  background: var(--color-surface-2);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
  color: var(--color-text-primary);
  font: 12px/1.5 var(--font-mono, monospace);
  white-space: pre;
}

.feedback__never {
  padding: var(--space-3);
  background: var(--color-surface-2);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
}

.feedback__never-title {
  font-size: 12px; font-weight: 600; letter-spacing: 0.04em;
  color: var(--color-text-secondary); text-transform: uppercase;
  margin-bottom: var(--space-1);
}

.feedback__never-list {
  margin: 0; padding-left: var(--space-5);
  font: var(--text-body-sm);
  color: var(--color-text-secondary);
  columns: 2;
  column-gap: var(--space-6);
}

.feedback__footer { flex-direction: column; align-items: stretch; }

.feedback__notice {
  font: var(--text-body-sm);
  color: var(--color-text-tertiary);
  margin: 0;
}

.feedback__actions {
  display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2);
}

.spin { animation: spin 0.8s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
</style>
