import { z } from 'zod'

const count = z.int().nonnegative()
const label = z
  .string()
  .trim()
  .min(1)
  .max(160)
  .regex(/^[^\p{C}]+$/u)
const rate = z.number().min(0).max(1e7)

const sample = z.strictObject({
  at: count.max(8.64e15),
  down: rate,
  up: rate,
})

const radio = z.strictObject({
  frequency: z.int().min(2000).max(7500),
  channel: count.max(255),
  width: count.max(320).nullable(),
  clients: count.max(10000).nullable(),
  busy: count.max(100).nullable().optional(),
  noise: z.int().min(-150).max(-1).nullable().optional(),
  signal: z.number().min(-150).max(0).nullable(),
})

export const snapshotSchema = z
  .strictObject({
    version: z.literal(1),
    at: count.max(8.64e15),
    model: label,
    firmware: label,
    target: label.nullable(),
    uptime: count,
    wan: z.boolean().nullable(),
    protocol: label.nullable(),
    cpu: z.number().min(0).max(100).nullable(),
    memory: count.positive(),
    available: count,
    temperature: z.number().min(-40).max(160).nullable(),
    radios: z.array(radio).max(32),
    samples: z.array(sample).max(3600),
  })
  .refine((data) => data.available <= data.memory)
  .refine((data) => data.samples.every((p, i, a) => p.at <= data.at && (!i || p.at > a[i - 1].at)))

export type Snapshot = z.infer<typeof snapshotSchema>
export type Sample = z.infer<typeof sample>
export type Radio = z.infer<typeof radio>
