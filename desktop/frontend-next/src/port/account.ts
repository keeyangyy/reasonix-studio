// What the retired feedback panels still read: whether anyone is signed in.
// The sign-in flow itself is gone with the account service.
export interface AccountUser {
  handle: string;
  email: string;
  label: string;
}

// signedIn with an error means the token is still here but the identity service
// could not be reached — never the same thing as being signed out.
export interface AccountState {
  signedIn: boolean;
  user?: AccountUser;
  expired?: boolean;
  error?: string;
}
