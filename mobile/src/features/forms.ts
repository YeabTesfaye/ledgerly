import { z } from 'zod';

const email = z.string().trim().toLowerCase().pipe(z.email('Enter a valid email address'));

export const loginForm = z.object({ email, password: z.string().min(1, 'Enter your password') });

export const registerForm = z.object({
  displayName: z.string().trim().min(1, 'Enter your name').max(50, 'At most 50 characters'),
  email,
  password: z.string().min(10, 'Use at least 10 characters').max(128, 'At most 128 characters'),
});
