import React, { useState, useEffect, useCallback } from 'react'
import OmniBar from './OmniBar'
import LiveConsole from './LiveConsole'
import TelemetryDashboard from './TelemetryDashboard'
import SecurityLab from './SecurityLab'
import { Terminal, Shield, Activity, MessageSquare, Play, Square } from 'lucide-react'

interface TaskUpdate {
  task_id: string
  agent_id: string
  phase: string
  status: 'running' | 'completed' | 'failed' | 'waiting'
  output?: string
  ram_mb?: number
  temp_c?: number
  duration_ms?: number
}

interface TelemetryData {
  ramHistory: number[]
  tempHistory: number[]
  taskQueueDepth: number
  activeAgent: string
  totalTasks: number
  completedTasks: number
  failedTasks: number
  retryCount: number
}

const defaultTelemetry: TelemetryData = {
  ramHistory: [],
  tempHistory: [],
  taskQueueDepth: 0,
  activeAgent: 'IDLE',
  totalTasks: 0,
  completedTasks: 0,
  failedTasks: 0,
  retryCount: 0,
}

export default function App() {
  const [activeTab, setActiveTab] = useState<'console' | 'security' | 'telemetry'>('console')
  const [isRunning, setIsRunning] = useState(false)
  const [telemetry, setTelemetry] = useState<TelemetryData>(defaultTelemetry)
  const [wsConnected, setWsConnected] = useState(false)
  const [consoleOutput, setConsoleOutput] = useState<string[]>([])
  const [isPaused, setIsPaused] = useState(false)

  const connectWebSocket = useCallback(() => {
    const wsUrl = `ws://${window.location.host}/ws`
    const ws = new WebSocket(wsUrl)

    ws.onopen = () => {
      setWsConnected(true)
      appendLog('[SYSTEM] WebSocket connected')
    }

    ws.onclose = () => {
      setWsConnected(false)
      appendLog('[SYSTEM] WebSocket disconnected - reconnecting...')
      setTimeout(connectWebSocket, 3000)
    }

    ws.onerror = (error) => {
      console.error('WebSocket error:', error)
      appendLog('[SYSTEM] WebSocket error')
    }

    ws.onmessage = (event) => {
      try {
        const data: TaskUpdate & { stasis_event?: string } = JSON.parse(event.data)
        
        // Handle Stasis Events
        if (data.stasis_event === 'engaged') {
          setIsPaused(true)
          appendLog('[STASIS] Session frozen - RAM evacuated')
          return
        }
        if (data.stasis_event === 'resumed') {
          setIsPaused(false)
          appendLog('[STASIS] Session resumed - Context restored')
          return
        }
        
        if (data.task_id && data.phase) {
          const timestamp = new Date().toLocaleTimeString()
          const logLine = `[${timestamp}] [${data.agent_id}] ${data.phase}: ${data.status}`
          appendLog(logLine)

          if (data.output) {
            appendLog(data.output)
          }

          setTelemetry(prev => ({
            ...prev,
            ramHistory: [...prev.ramHistory.slice(-99), data.ram_mb || 0],
            tempHistory: [...prev.tempHistory.slice(-99), data.temp_c || 0],
            activeAgent: data.agent_id,
            totalTasks: prev.totalTasks + (data.phase === 'started' ? 1 : 0),
            completedTasks: prev.completedTasks + (data.status === 'completed' ? 1 : 0),
            failedTasks: prev.failedTasks + (data.status === 'failed' ? 1 : 0),
          }))
        }
      } catch (e) {
        console.error('Failed to parse WebSocket message:', e)
      }
    }

    return ws
  }, [])

  const appendLog = useCallback((line: string) => {
    setConsoleOutput(prev => [...prev.slice(-999), line])
  }, [])

  useEffect(() => {
    const ws = connectWebSocket()
    return () => {
      ws.close()
    }
  }, [connectWebSocket])

  const handleSubmit = async (prompt: string, attachments: File[]) => {
    if (isPaused) {
      appendLog('[ERROR] Cannot submit tasks while session is paused')
      return
    }

    setIsRunning(true)
    appendLog(`[USER] Submitting swarm task...`)
    
    try {
      const response = await fetch('/api/v1/submit', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          mode: 'swarm',
          prompt_text: prompt,
          attachments: attachments.map(f => f.name),
          timestamp: new Date().toISOString(),
        }),
      })

      if (!response.ok) {
        throw new Error(`HTTP ${response.status}`)
      }

      const result = await response.json()
      appendLog(`[SYSTEM] Task queued: ${result.task_id}`)
    } catch (error) {
      appendLog(`[ERROR] Failed to submit task: ${error}`)
      setIsRunning(false)
    }
  }

  const handlePowerStop = async () => {
    if (isPaused) {
      // Resume
      try {
        appendLog('[STASIS] Requesting session resume...')
        const response = await fetch('/api/v1/stasis/resume', { method: 'POST' })
        if (!response.ok) throw new Error('Failed to resume')
        setIsPaused(false)
        setIsRunning(false)
      } catch (error) {
        appendLog(`[ERROR] Failed to resume: ${error}`)
      }
    } else {
      // Pause
      try {
        appendLog('[STASIS] Engaging emergency pause...')
        const response = await fetch('/api/v1/stasis/engage', { method: 'POST' })
        if (!response.ok) throw new Error('Failed to pause')
        setIsPaused(true)
        setIsRunning(false)
      } catch (error) {
        appendLog(`[ERROR] Failed to pause: ${error}`)
      }
    }
  }

  return (
    <div className="min-h-screen bg-swarm-bg flex flex-col">
      {/* Header */}
      <header className="glass-panel border-b border-swarm-border px-6 py-4">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-4">
            <h1 className="text-2xl font-bold gradient-text">CodingSwarm v1.0</h1>
            <div className="flex items-center gap-2 text-sm">
              <span className={`status-indicator ${wsConnected ? 'status-running' : 'status-error'}`} />
              <span className="text-swarm-muted">{wsConnected ? 'Connected' : 'Disconnected'}</span>
            </div>
          </div>
          
          <div className="flex items-center gap-4">
            <div className="flex items-center gap-2 text-sm">
              <Activity className="w-4 h-4 text-swarm-primary" />
              <span className="text-swarm-muted">RAM:</span>
              <span className="font-mono">
                {telemetry.ramHistory.length > 0 
                  ? `${(telemetry.ramHistory[telemetry.ramHistory.length - 1] / 1024).toFixed(1)}GB`
                  : '--'}
              </span>
            </div>
            
            {isPaused && (
              <div className="flex items-center gap-2 px-3 py-1 bg-swarm-warning/20 text-swarm-warning rounded-full text-xs">
                <span>🧊 STASIS MODE</span>
              </div>
            )}
          </div>
        </div>
      </header>

      {/* Main Content */}
      <div className="flex-1 flex overflow-hidden">
        {/* Sidebar */}
        <aside className="w-64 glass-panel border-r border-swarm-border p-4 flex flex-col gap-2">
          <nav className="space-y-1">
            <button
              onClick={() => setActiveTab('console')}
              className={`w-full flex items-center gap-3 px-3 py-2 rounded-lg transition-colors ${
                activeTab === 'console'
                  ? 'bg-swarm-primary/20 text-swarm-primary'
                  : 'text-swarm-muted hover:bg-swarm-panel hover:text-swarm-text'
              }`}
            >
              <Terminal className="w-5 h-5" />
              Console
            </button>
            
            <button
              onClick={() => setActiveTab('security')}
              className={`w-full flex items-center gap-3 px-3 py-2 rounded-lg transition-colors ${
                activeTab === 'security'
                  ? 'bg-swarm-primary/20 text-swarm-primary'
                  : 'text-swarm-muted hover:bg-swarm-panel hover:text-swarm-text'
              }`}
            >
              <Shield className="w-5 h-5" />
              Security Lab
            </button>
            
            <button
              onClick={() => setActiveTab('telemetry')}
              className={`w-full flex items-center gap-3 px-3 py-2 rounded-lg transition-colors ${
                activeTab === 'telemetry'
                  ? 'bg-swarm-primary/20 text-swarm-primary'
                  : 'text-swarm-muted hover:bg-swarm-panel hover:text-swarm-text'
              }`}
            >
              <Activity className="w-5 h-5" />
              Telemetry
            </button>
          </nav>

          {/* Status Panel */}
          <div className="mt-auto pt-4 border-t border-swarm-border space-y-3">
            <div className="text-xs text-swarm-muted">
              <div className="flex justify-between mb-1">
                <span>Active Agent</span>
                <span className="font-mono text-swarm-text">{telemetry.activeAgent}</span>
              </div>
              <div className="flex justify-between mb-1">
                <span>Queue Depth</span>
                <span className="font-mono text-swarm-text">{telemetry.taskQueueDepth}</span>
              </div>
              <div className="flex justify-between mb-1">
                <span>Completed</span>
                <span className="font-mono text-swarm-success">{telemetry.completedTasks}</span>
              </div>
              <div className="flex justify-between">
                <span>Failed</span>
                <span className="font-mono text-swarm-error">{telemetry.failedTasks}</span>
              </div>
            </div>
          </div>
        </aside>

        {/* Main Panel */}
        <main className="flex-1 flex flex-col overflow-hidden">
          {/* OmniBar with Power Stop */}
          <div className="p-4 border-b border-swarm-border">
            <OmniBar 
              onSubmit={handleSubmit} 
              isProcessing={isRunning}
              onPause={handlePowerStop}
              onResume={handlePowerStop}
              isPaused={isPaused}
            />
          </div>

          {/* Tab Content */}
          <div className="flex-1 overflow-hidden">
            {activeTab === 'console' && (
              <LiveConsole output={consoleOutput} isRunning={isRunning} />
            )}
            {activeTab === 'security' && (
              <SecurityLab onStartTask={() => {}} onEndTask={() => {}} />
            )}
            {activeTab === 'telemetry' && (
              <TelemetryDashboard telemetry={telemetry} />
            )}
          </div>
        </main>
      </div>
    </div>
  )
}
