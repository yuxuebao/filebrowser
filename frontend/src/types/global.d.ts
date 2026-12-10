export {};

/** Runtime configuration injected by the Go server into index.html. */
interface FileBrowserConfig {
  AuthMethod: string;
  BaseURL: string;
  CSS: boolean;
  Color: string;
  DisableExternal: boolean;
  DisableUsedPercentage: boolean;
  EnableExec: boolean;
  EnableThumbs: boolean;
  LogoutPage: string;
  LoginPage: boolean;
  Name: string;
  NoAuth: boolean;
  ReCaptcha: string;
  ReCaptchaHost?: string;
  ReCaptchaKey?: string;
  ResizePreview: boolean;
  Signup: boolean;
  StaticURL: string;
  Theme: UserTheme;
  TusSettings: TusSettings;
  Version: string;
  HideLoginButton?: boolean;
}

interface ReCaptcha {
  ready: (callback: () => void) => void;
  render: (container: string, parameters: object) => number;
  reset: (widgetId?: number) => void;
  getResponse: (widgetId?: number) => string;
}

declare global {
  interface Window {
    FileBrowser: FileBrowserConfig;
    grecaptcha: ReCaptcha;
  }

  interface HTMLElement {
    clickOutsideEvent?: (event: Event) => void;
  }
}
