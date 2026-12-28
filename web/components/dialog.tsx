"use client";

import { type ReactNode, useEffect, useId, useLayoutEffect, useRef } from "react";

type DialogProps = {
  kicker: string;
  title: string;
  className?: string;
  error?: string | null;
  onClose: () => void;
  children: ReactNode;
};

// The browser places a modal <dialog> above the page, traps focus, and returns it on close.
export function Dialog({ kicker, title, className = "", error, onClose, children }: DialogProps) {
  const dialog = useRef<HTMLDialogElement>(null);
  const alert = useRef<HTMLDivElement>(null);
  const titleID = useId();

  useLayoutEffect(() => {
    const element = dialog.current;
    if (!element) return;
    const overflow = document.body.style.overflow;
    element.showModal();
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = overflow;
      element.close();
    };
  }, []);

  useEffect(() => {
    if (error) alert.current?.scrollIntoView({ block: "center" });
  }, [error]);

  return (
    <dialog
      ref={dialog}
      className={`modal-sheet ${className}`}
      aria-labelledby={titleID}
      onCancel={(event) => {
        if (event.target !== event.currentTarget) return;
        event.preventDefault();
        onClose();
      }}
      onClose={() => { if (dialog.current && !dialog.current.open) onClose(); }}
      onMouseDown={(event) => { if (event.target === event.currentTarget) onClose(); }}
    >
      <div className="modal-content">
        <div className="modal-header">
          <div><p className="kicker">{kicker}</p><h2 id={titleID}>{title}</h2></div>
          <button className="icon-button" type="button" onClick={onClose} aria-label="Close">×</button>
        </div>
        {error ? <div className="form-error modal-error" role="alert" ref={alert}>{error}</div> : null}
        {children}
      </div>
    </dialog>
  );
}
