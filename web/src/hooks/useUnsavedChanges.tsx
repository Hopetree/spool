import { useCallback, useEffect, useRef } from "react";
import { Modal } from "antd";
import { useBlocker, type Blocker } from "react-router-dom";

/**
 * Blocks client-side navigation while `dirty` is true and guards browser
 * refresh/close. Call `allowNavigation` before navigating after a save.
 */
export function useUnsavedChanges(dirty: boolean) {
  const allowRef = useRef(false);
  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      dirty &&
      !allowRef.current &&
      currentLocation.pathname !== nextLocation.pathname &&
      nextLocation.pathname !== "/login",
  );

  const allowNavigation = useCallback(() => {
    allowRef.current = true;
  }, []);

  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [dirty]);

  return { blocker, allowNavigation };
}

export function UnsavedChangesModal({ blocker }: { blocker: Blocker }) {
  return (
    <Modal
      open={blocker.state === "blocked"}
      title="有未保存的修改"
      okText="离开"
      cancelText="继续编辑"
      okButtonProps={{ danger: true }}
      maskClosable={false}
      closable={false}
      transitionName=""
      maskTransitionName=""
      onOk={() => {
        if (blocker.state === "blocked") blocker.proceed();
      }}
      onCancel={() => {
        if (blocker.state === "blocked") blocker.reset();
      }}
    >
      离开当前页面后，本次编辑内容将丢失。确定要离开吗？
    </Modal>
  );
}
