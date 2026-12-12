import { createPortal } from 'react-dom';

// Modals render straight into <body>, outside the view wrapper. Any transform,
// filter or will-change on an ancestor makes that ancestor the containing block
// of position: fixed, so a backdrop left inside a view stretches over the whole
// scroll height and the dialog lands mid-page instead of over the viewport.
export default function ModalBackdrop({ children, ...props }) {
  return createPortal(
    <div className="modal-backdrop" {...props}>{children}</div>,
    document.body,
  );
}
