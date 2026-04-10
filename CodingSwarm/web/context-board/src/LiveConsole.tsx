import React, { useEffect, useRef } from 'react'
import { Terminal as XTerm } from 'xterm'
import { FitAddon } from 'xterm-addon-fit'
import { Play, Pause, Trash2, Download } from 'lucide-react'
import 'xterm/css/xterm.css'

interface LiveConsoleProps {
  output: string[]
  isRunning: boolean
}

export default function LiveConsole({ output, isRunning }: LiveConsoleProps) {
  const terminalRef = useRef<HTMLDivElement>(null)
  const xtermRef = useRef<XTerm | null>(null)
  const fitAddonRef = useRef<FitAddon | null>(null)

  useEffect(() => {
    if (!terminalRef.current || xtermRef.current) return

    // Initialize XTerm
    const term = new XTerm({
      cursorBlink: true,
      fontSize: 14,
      fontFamily: "'JetBrains Mono', monospace",
      theme: {
        background: '#0a0a0f',
        foreground: '#e4e4e7',
        cursor: '#6366f1',
        cursorAccent: '#0a0a0f',
        selection: 'rgba(99, 102, 241, 0.3)',
        black: '#18181b',
        red: '#ef4444',
        green: '#10b981',
        yellow: '#f59e0b',
        blue: '#6366f1',
        magenta: '#8b5cf6',
        cyan: '#06b6d4',
        white: '#e4e4e7',
        brightBlack: '#3f3f46',
        brightRed: '#f87171',
        brightGreen: '#34d399',
        brightYellow: '#fbbf24',
        brightBlue: '#818cf8',
        brightMagenta: '#a78bfa',
        brightCyan: '#22d3ee',
        brightWhite: '#fafafa',
      },
      scrollback: 10000,
      convertEol: true,
    })

    const fitAddon = new FitAddon()
    term.loadAddon(fitAddon)
    term.open(terminalRef.current)
    fitAddon.fit()

    xtermRef.current = term
    fitAddonRef.current = fitAddon

    // Handle resize
    const handleResize = () => fitAddon.fit()
    window.addEventListener('resize', handleResize)

    return () => {
      window.removeEventListener('resize', handleResize)
      term.dispose()
      xtermRef.current = null
      fitAddonRef.current = null
    }
  }, [])

  // Update terminal content when output changes
  useEffect(() => {
    if (!xtermRef.current) return

    const term = xtermRef.current
    term.clear()

    output.forEach((line, index) => {
      if (line.startsWith('[ERROR]')) {
        term.writeln(`\x1b[31m${line}\x1b[0m`)
      } else if (line.startsWith('[SYSTEM]')) {
        term.writeln(`\x1b[36m${line}\x1b[0m`)
      } else if (line.startsWith('[USER]')) {
        term.writeln(`\x1b[33m${line}\x1b[0m`)
      } else if (line.includes('completed') || line.includes('PASS')) {
        term.writeln(`\x1b[32m${line}\x1b[0m`)
      } else if (line.includes('failed') || line.includes('FAIL')) {
        term.writeln(`\x1b[31m${line}\x1b[0m`)
      } else if (line.includes('running') || line.includes('WAITING')) {
        term.writeln(`\x1b[33m${line}\x1b[0m`)
      } else {
        term.writeln(line)
      }
    })

    // Auto-scroll to bottom
    term.scrollToBottom()
  }, [output])

  // Handle window resize
  useEffect(() => {
    if (fitAddonRef.current) {
      fitAddonRef.current.fit()
    }
  }, [isRunning])

  const handleClear = () => {
    if (xtermRef.current) {
      xtermRef.current.clear()
    }
  }

  const handleExport = () => {
    const blob = new Blob(output, { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `swarm-console-${new Date().toISOString().slice(0, 19)}.log`
    a.click()
    URL.revokeObjectURL(url)
  }

  return (
    <div className="h-full flex flex-col">
      {/* Toolbar */}
      <div className="flex items-center justify-between px-4 py-2 border-b border-swarm-border bg-swarm-panel/50">
        <div className="flex items-center gap-3">
          <div className="flex items-center gap-2">
            <span className={`status-indicator ${isRunning ? 'status-running' : 'status-idle'}`} />
            <span className="text-sm text-swarm-muted">
              {isRunning ? 'Executing...' : 'Idle'}
            </span>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={handleClear}
            className="flex items-center gap-2 px-3 py-1.5 text-sm text-swarm-muted hover:text-swarm-text hover:bg-swarm-panel rounded-lg transition-colors"
          >
            <Trash2 className="w-4 h-4" />
            Clear
          </button>
          <button
            onClick={handleExport}
            className="flex items-center gap-2 px-3 py-1.5 text-sm text-swarm-muted hover:text-swarm-text hover:bg-swarm-panel rounded-lg transition-colors"
          >
            <Download className="w-4 h-4" />
            Export
          </button>
        </div>
      </div>

      {/* Terminal */}
      <div className="flex-1 overflow-hidden">
        <div ref={terminalRef} className="h-full w-full" />
      </div>

      {/* Status Bar */}
      <div className="px-4 py-2 border-t border-swarm-border bg-swarm-panel/50 text-xs text-swarm-muted flex items-center justify-between">
        <span>Lines: {output.length}</span>
        <span className="font-mono">
          {isRunning ? '⚡ MLX Runtime Active' : '○ Ready for input'}
        </span>
      </div>
    </div>
  )
}
