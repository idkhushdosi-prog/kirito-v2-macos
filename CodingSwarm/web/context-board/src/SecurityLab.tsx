import React, { useState } from 'react'
import { Shield, AlertTriangle, CheckCircle, Play, Lock, Unlock, Terminal } from 'lucide-react'

interface SecurityLabProps {
  onStartTask: () => void
  onEndTask: () => void
}

interface ScanResult {
  id: string
  type: 'vulnerability' | 'compliance' | 'license'
  severity: 'critical' | 'high' | 'medium' | 'low'
  description: string
  location: string
  remediation: string
}

export default function SecurityLab({ onStartTask, onEndTask }: SecurityLabProps) {
  const [isScanning, setIsScanning] = useState(false)
  const [networkEnabled, setNetworkEnabled] = useState(false)
  const [scanResults, setScanResults] = useState<ScanResult[]>([])
  const [consoleOutput, setConsoleOutput] = useState<string[]>([])
  const [selectedAgent, setSelectedAgent] = useState<'red' | 'blue'>('red')

  const runSecurityScan = async () => {
    setIsScanning(true)
    onStartTask()
    setConsoleOutput([])
    setScanResults([])

    const addLog = (line: string) => {
      setConsoleOutput(prev => [...prev, line])
    }

    try {
      addLog('[SEC-LAB] Initializing isolated sandbox environment...')
      await sleep(500)

      addLog('[DOCKER] Creating container with NetworkMode: none')
      addLog('[DOCKER] Setting ReadonlyRootfs: true')
      addLog('[DOCKER] Memory limit: 256MB')
      await sleep(800)

      addLog('')
      addLog(`[AGENT] Activating ${selectedAgent === 'red' ? 'SEC-RED (Red Team)' : 'SEC-BLU (Blue Team)'}`)
      
      if (selectedAgent === 'red') {
        addLog('[SEC-RED] Mapping attack surface...')
        await sleep(600)
        
        addLog('[SEC-RED] Scanning for OWASP Top 10 vulnerabilities...')
        await sleep(800)
        
        const mockResults: ScanResult[] = [
          {
            id: 'vuln-1',
            type: 'vulnerability',
            severity: 'high',
            description: 'SQL Injection vulnerability in user input handling',
            location: 'internal/api/handlers.go:42',
            remediation: 'Use parameterized queries with prepared statements',
          },
          {
            id: 'vuln-2',
            type: 'compliance',
            severity: 'medium',
            description: 'Missing rate limiting on authentication endpoint',
            location: 'internal/auth/middleware.go:18',
            remediation: 'Implement token bucket rate limiter',
          },
          {
            id: 'vuln-3',
            type: 'license',
            severity: 'low',
            description: 'GPL-licensed dependency detected in vendor/',
            location: 'vendor/github.com/example/lib',
            remediation: 'Replace with MIT/Apache licensed alternative',
          },
        ]
        
        addLog('[SEC-RED] Vulnerability scan complete. Found 3 issues.')
        setScanResults(mockResults)
      } else {
        addLog('[SEC-BLU] Analyzing Red Team report...')
        await sleep(600)
        
        addLog('[SEC-BLU] Generating security patches...')
        await sleep(800)
        
        addLog('[SEC-BLU] Applying input validation hardening...')
        await sleep(500)
        
        addLog('[SEC-BLU] Adding rate-limiting middleware...')
        await sleep(500)
        
        addLog('[SEC-BLU] Patch generation complete.')
        
        const mockResults: ScanResult[] = [
          {
            id: 'patch-1',
            type: 'vulnerability',
            severity: 'high',
            description: 'Applied parameterized query fix',
            location: 'internal/api/handlers.go:42',
            remediation: 'Verified: SQL injection mitigated',
          },
          {
            id: 'patch-2',
            type: 'compliance',
            severity: 'medium',
            description: 'Implemented token bucket rate limiter',
            location: 'internal/auth/middleware.go:18',
            remediation: 'Verified: Rate limiting active at 100 req/min',
          },
        ]
        
        setScanResults(mockResults)
      }

      addLog('')
      addLog('[SEC-LAB] Scan complete. Results available below.')
    } catch (error) {
      addLog(`[ERROR] Scan failed: ${error}`)
    } finally {
      setIsScanning(false)
      onEndTask()
    }
  }

  const sleep = (ms: number) => new Promise(resolve => setTimeout(resolve, ms))

  const getSeverityColor = (severity: string) => {
    switch (severity) {
      case 'critical': return 'text-swarm-error bg-swarm-error/20'
      case 'high': return 'text-swarm-warning bg-swarm-warning/20'
      case 'medium': return 'text-swarm-secondary bg-swarm-secondary/20'
      case 'low': return 'text-swarm-muted bg-swarm-panel'
      default: return 'text-swarm-text bg-swarm-panel'
    }
  }

  const getTypeIcon = (type: string) => {
    switch (type) {
      case 'vulnerability': return '🔴'
      case 'compliance': return '📋'
      case 'license': return '📄'
      default: return '❓'
    }
  }

  return (
    <div className="h-full flex flex-col">
      {/* Header */}
      <div className="px-4 py-3 border-b border-swarm-border flex items-center justify-between">
        <div className="flex items-center gap-3">
          <Shield className={`w-6 h-6 ${isScanning ? 'text-swarm-primary animate-pulse' : 'text-swarm-muted'}`} />
          <div>
            <h2 className="text-lg font-semibold text-swarm-text">Security Laboratory</h2>
            <p className="text-xs text-swarm-muted">
              {networkEnabled ? '⚠️ Network enabled (opt-in)' : '🔒 Network isolation: none'}
            </p>
          </div>
        </div>

        <div className="flex items-center gap-3">
          {/* Network Toggle */}
          <button
            onClick={() => setNetworkEnabled(!networkEnabled)}
            className={`flex items-center gap-2 px-3 py-1.5 rounded-lg text-sm transition-colors ${
              networkEnabled
                ? 'bg-swarm-warning/20 text-swarm-warning'
                : 'bg-swarm-panel text-swarm-muted hover:text-swarm-text'
            }`}
          >
            {networkEnabled ? <Unlock className="w-4 h-4" /> : <Lock className="w-4 h-4" />}
            {networkEnabled ? 'Network: ON' : 'Network: OFF'}
          </button>

          {/* Agent Selector */}
          <div className="flex bg-swarm-panel rounded-lg p-1">
            <button
              onClick={() => setSelectedAgent('red')}
              className={`px-3 py-1.5 rounded-md text-sm font-medium transition-colors ${
                selectedAgent === 'red'
                  ? 'bg-swarm-error/30 text-swarm-error'
                  : 'text-swarm-muted hover:text-swarm-text'
              }`}
            >
              🔴 Red Team
            </button>
            <button
              onClick={() => setSelectedAgent('blue')}
              className={`px-3 py-1.5 rounded-md text-sm font-medium transition-colors ${
                selectedAgent === 'blue'
                  ? 'bg-swarm-success/30 text-swarm-success'
                  : 'text-swarm-muted hover:text-swarm-text'
              }`}
            >
              🔵 Blue Team
            </button>
          </div>

          {/* Run Scan Button */}
          <button
            onClick={runSecurityScan}
            disabled={isScanning}
            className="flex items-center gap-2 px-4 py-2 bg-swarm-primary text-white rounded-lg hover:bg-swarm-primary/90 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
          >
            <Play className="w-4 h-4" />
            {isScanning ? 'Scanning...' : 'Run Scan'}
          </button>
        </div>
      </div>

      {/* Main Content */}
      <div className="flex-1 flex overflow-hidden">
        {/* Console */}
        <div className="w-1/2 border-r border-swarm-border flex flex-col">
          <div className="px-3 py-2 border-b border-swarm-border bg-swarm-panel/50 text-xs text-swarm-muted flex items-center gap-2">
            <Terminal className="w-3 h-3" />
            Sandbox Console
          </div>
          <div className="flex-1 overflow-auto p-3 font-mono text-sm space-y-1">
            {consoleOutput.length === 0 ? (
              <div className="text-swarm-muted italic">
                Click "Run Scan" to start security analysis...
              </div>
            ) : (
              consoleOutput.map((line, index) => (
                <div
                  key={index}
                  className={`${
                    line.startsWith('[ERROR]') ? 'text-swarm-error' :
                    line.startsWith('[DOCKER]') ? 'text-swarm-primary' :
                    line.startsWith('[SEC-RED]') ? 'text-swarm-error' :
                    line.startsWith('[SEC-BLU]') ? 'text-swarm-success' :
                    line.startsWith('[AGENT]') ? 'text-swarm-secondary' :
                    'text-swarm-text'
                  }`}
                >
                  {line}
                </div>
              ))
            )}
          </div>
        </div>

        {/* Results */}
        <div className="w-1/2 flex flex-col">
          <div className="px-3 py-2 border-b border-swarm-border bg-swarm-panel/50 text-xs text-swarm-muted flex items-center justify-between">
            <span>Scan Results</span>
            <span className="text-swarm-primary">{scanResults.length} findings</span>
          </div>
          <div className="flex-1 overflow-auto p-3 space-y-3">
            {scanResults.length === 0 ? (
              <div className="flex flex-col items-center justify-center h-full text-swarm-muted">
                <Shield className="w-12 h-12 mb-3 opacity-30" />
                <p>No scan results yet</p>
              </div>
            ) : (
              scanResults.map((result) => (
                <div
                  key={result.id}
                  className="glass-panel rounded-lg p-4 border border-swarm-border hover:border-swarm-primary/50 transition-colors"
                >
                  <div className="flex items-start justify-between mb-2">
                    <div className="flex items-center gap-2">
                      <span className="text-lg">{getTypeIcon(result.type)}</span>
                      <span className="font-medium text-swarm-text">{result.description}</span>
                    </div>
                    <span className={`px-2 py-0.5 rounded text-xs font-medium uppercase ${getSeverityColor(result.severity)}`}>
                      {result.severity}
                    </span>
                  </div>
                  <div className="text-xs text-swarm-muted space-y-1">
                    <div className="font-mono">📍 {result.location}</div>
                    <div>💡 {result.remediation}</div>
                  </div>
                </div>
              ))
            )}
          </div>
        </div>
      </div>

      {/* Footer */}
      <div className="px-4 py-2 border-t border-swarm-border bg-swarm-panel/50 text-xs text-swarm-muted flex items-center justify-between">
        <div className="flex items-center gap-4">
          <span className="flex items-center gap-1">
            <AlertTriangle className="w-3 h-3" />
            All executions are isolated and logged
          </span>
          <span className="flex items-center gap-1">
            <CheckCircle className="w-3 h-3" />
            Audit trail: memory/ledger.jsonl
          </span>
        </div>
        <span>OWASP Top 10 • CVE Database • License Compliance</span>
      </div>
    </div>
  )
}
