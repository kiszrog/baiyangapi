import { createFileRoute } from '@tanstack/react-router'
import { ChannelHealth } from '@/features/channel-health'

export const Route = createFileRoute('/health')({ component: ChannelHealth })
