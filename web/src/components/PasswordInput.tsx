import { useState, type InputHTMLAttributes } from 'react'

// A password input with a show/hide toggle (#308) -- matches the general idea of Seerr's own
// SensitiveInput component (src/components/Common/SensitiveInput/index.tsx), not its code: no
// Formik/react-hook-form binding here, since this app has neither dependency.
export function PasswordInput({ className, ...rest }: InputHTMLAttributes<HTMLInputElement>) {
  const [visible, setVisible] = useState(false)

  return (
    <div className="password-input">
      <input {...rest} type={visible ? 'text' : 'password'} className={className} />
      <button
        type="button"
        className="password-toggle"
        aria-label={visible ? 'Hide password' : 'Show password'}
        aria-pressed={visible}
        onClick={() => setVisible((v) => !v)}
        tabIndex={-1}
      >
        {visible ? (
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="2">
            <path d="M3 3l18 18M10.6 10.6a2 2 0 002.8 2.8M9.3 5.3A10.6 10.6 0 0112 5c6 0 9.5 5.5 9.9 7-0.2.7-1 2.3-2.5 3.8M6.4 6.4C4 8 2.3 10.3 2.1 12c.4 1.5 3.9 7 9.9 7 1 0 1.9-.1 2.8-.4" />
          </svg>
        ) : (
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="2">
            <path d="M2.1 12S5.6 5 12 5s9.9 7 9.9 7-3.5 7-9.9 7-9.9-7-9.9-7z" />
            <circle cx="12" cy="12" r="3" />
          </svg>
        )}
      </button>
    </div>
  )
}
