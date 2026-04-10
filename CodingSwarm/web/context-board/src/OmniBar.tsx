import React, { useState, useRef, useEffect, useCallback } from 'react'
import { Mic, MicOff, Paperclip, X, Send, Volume2 } from 'lucide-react'

interface Attachment {
  name: string
  type: 'file' | 'folder' | 'code'
  content?: string
}

interface OmniBarProps {
  onSubmit: (prompt: string, mode: 'swarm' | 'sandbox') => void
  disabled: boolean
}

export default function OmniBar({ onSubmit, disabled }: OmniBarProps) {
  const [prompt, setPrompt] = useState('')
  const [mode, setMode] = useState<'swarm' | 'sandbox'>('swarm')
  const [attachments, setAttachments] = useState<Attachment[]>([])
  const [isRecording, setIsRecording] = useState(false)
  const [isExpanded, setIsExpanded] = useState(false)
  
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const recognitionRef = useRef<any>(null)

  // Auto-resize textarea
  useEffect(() => {
    if (textareaRef.current) {
      textareaRef.current.style.height = 'auto'
      textareaRef.current.style.height = `${Math.min(textareaRef.current.scrollHeight, 300)}px`
    }
  }, [prompt])

  // Initialize speech recognition
  useEffect(() => {
    if ('SpeechRecognition' in window || 'webkitSpeechRecognition' in window) {
      const SpeechRecognition = (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition
      recognitionRef.current = new SpeechRecognition()
      recognitionRef.current.continuous = true
      recognitionRef.current.interimResults = true
      recognitionRef.current.lang = 'en-US'

      recognitionRef.current.onresult = (event: any) => {
        let transcript = ''
        for (let i = 0; i < event.results.length; i++) {
          transcript += event.results[i][0].transcript
        }
        setPrompt(prev => prev + ' ' + transcript)
      }

      recognitionRef.current.onend = () => {
        setIsRecording(false)
      }
    }
  }, [])

  const handleToggleRecording = () => {
    if (!recognitionRef.current) {
      alert('Speech recognition not supported in this browser')
      return
    }

    if (isRecording) {
      recognitionRef.current.stop()
      setIsRecording(false)
    } else {
      recognitionRef.current.start()
      setIsRecording(true)
    }
  }

  const handleFileDrop = useCallback((e: React.DragEvent) => {
    e.preventDefault()
    e.stopPropagation()

    const files = Array.from(e.dataTransfer.files)
    const newAttachments: Attachment[] = files.map(file => ({
      name: file.name,
      type: file.type.includes('text') || file.name.match(/\.(go|py|ts|tsx|js|jsx|json|md)$/) ? 'code' : 'file',
    }))

    setAttachments(prev => [...prev, ...newAttachments])
  }, [])

  const handleFileSelect = (e: React.ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(e.target.files || [])
    const newAttachments: Attachment[] = files.map(file => ({
      name: file.name,
      type: file.type.includes('text') || file.name.match(/\.(go|py|ts|tsx|js|jsx|json|md)$/) ? 'code' : 'file',
    }))

    setAttachments(prev => [...prev, ...newAttachments])
    if (fileInputRef.current) {
      fileInputRef.current.value = ''
    }
  }

  const removeAttachment = (index: number) => {
    setAttachments(prev => prev.filter((_, i) => i !== index))
  }

  const handleSubmit = () => {
    if (!prompt.trim() && attachments.length === 0) return
    if (disabled) return

    onSubmit(prompt, mode)
    setPrompt('')
    setAttachments([])
    setIsExpanded(false)
  }

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      handleSubmit()
    }
  }

  return (
    <div className="w-full">
      {/* Mode Selector */}
      <div className="flex gap-2 mb-3">
        <button
          onClick={() => setMode('swarm')}
          className={`px-4 py-2 rounded-lg text-sm font-medium transition-colors ${
            mode === 'swarm'
              ? 'bg-swarm-primary text-white'
              : 'bg-swarm-panel text-swarm-muted hover:text-swarm-text'
          }`}
        >
          🐝 Swarm Mode
        </button>
        <button
          onClick={() => setMode('sandbox')}
          className={`px-4 py-2 rounded-lg text-sm font-medium transition-colors ${
            mode === 'sandbox'
              ? 'bg-swarm-primary text-white'
              : 'bg-swarm-panel text-swarm-muted hover:text-swarm-text'
          }`}
        >
          🛡️ Sandbox Mode
        </button>
      </div>

      {/* Input Area */}
      <div
        className={`relative glass-panel rounded-xl border transition-all duration-200 ${
          isExpanded ? 'border-swarm-primary/50' : 'border-swarm-border'
        }`}
        onDragOver={(e) => {
          e.preventDefault()
          e.stopPropagation()
        }}
        onDrop={handleFileDrop}
      >
        {/* Attachments */}
        {attachments.length > 0 && (
          <div className="flex flex-wrap gap-2 p-3 border-b border-swarm-border">
            {attachments.map((att, index) => (
              <div
                key={index}
                className="flex items-center gap-2 px-3 py-1.5 bg-swarm-panel rounded-lg text-sm"
              >
                <span className="text-swarm-muted">
                  {att.type === 'code' ? '📄' : att.type === 'folder' ? '📁' : '📎'}
                </span>
                <span className="text-swarm-text max-w-[150px] truncate">{att.name}</span>
                <button
                  onClick={() => removeAttachment(index)}
                  className="text-swarm-muted hover:text-swarm-error transition-colors"
                >
                  <X className="w-3 h-3" />
                </button>
              </div>
            ))}
          </div>
        )}

        {/* Textarea */}
        <div className="p-3">
          <textarea
            ref={textareaRef}
            value={prompt}
            onChange={(e) => setPrompt(e.target.value)}
            onKeyDown={handleKeyDown}
            onFocus={() => setIsExpanded(true)}
            placeholder={
              mode === 'swarm'
                ? "Describe what you want to build... (e.g., 'Create a REST API with Go and PostgreSQL')"
                : "Enter code or commands to test in isolated sandbox..."
            }
            disabled={disabled}
            rows={1}
            className="w-full bg-transparent border-none outline-none resize-none text-swarm-text placeholder-swarm-muted min-h-[40px] max-h-[300px]"
          />
        </div>

        {/* Toolbar */}
        <div className="flex items-center justify-between p-3 border-t border-swarm-border">
          <div className="flex items-center gap-2">
            <button
              onClick={() => fileInputRef.current?.click()}
              className="p-2 text-swarm-muted hover:text-swarm-text hover:bg-swarm-panel rounded-lg transition-colors"
              title="Attach files"
            >
              <Paperclip className="w-5 h-5" />
            </button>
            <input
              ref={fileInputRef}
              type="file"
              multiple
              onChange={handleFileSelect}
              className="hidden"
            />

            <button
              onClick={handleToggleRecording}
              className={`p-2 rounded-lg transition-colors ${
                isRecording
                  ? 'text-swarm-error bg-swarm-error/20 animate-pulse'
                  : 'text-swarm-muted hover:text-swarm-text hover:bg-swarm-panel'
              }`}
              title="Voice input"
            >
              {isRecording ? <MicOff className="w-5 h-5" /> : <Mic className="w-5 h-5" />}
            </button>

            <button
              onClick={() => {
                const utterance = new SpeechSynthesisUtterance(prompt)
                window.speechSynthesis.speak(utterance)
              }}
              className="p-2 text-swarm-muted hover:text-swarm-text hover:bg-swarm-panel rounded-lg transition-colors"
              title="Read aloud"
            >
              <Volume2 className="w-5 h-5" />
            </button>
          </div>

          <div className="flex items-center gap-3">
            <span className="text-xs text-swarm-muted">
              {prompt.length}/4000
            </span>
            <button
              onClick={handleSubmit}
              disabled={disabled || (!prompt.trim() && attachments.length === 0)}
              className="flex items-center gap-2 px-4 py-2 bg-swarm-primary text-white rounded-lg hover:bg-swarm-primary/90 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            >
              <Send className="w-4 h-4" />
              Run
            </button>
          </div>
        </div>

        {/* Drop Zone Overlay */}
        <div
          className={`absolute inset-0 bg-swarm-primary/10 border-2 border-dashed border-swarm-primary rounded-xl pointer-events-none transition-opacity ${
            isExpanded ? 'opacity-100' : 'opacity-0'
          }`}
        >
          <div className="absolute inset-0 flex items-center justify-center">
            <div className="text-center text-swarm-primary">
              <Paperclip className="w-12 h-12 mx-auto mb-2 opacity-50" />
              <p className="text-sm font-medium">Drop files here</p>
            </div>
          </div>
        </div>
      </div>

      {/* Quick Tips */}
      {!isExpanded && (
        <div className="mt-2 flex gap-4 text-xs text-swarm-muted">
          <span>💡 Press Enter to submit</span>
          <span>📎 Drag & drop files</span>
          <span>🎤 Click mic for voice input</span>
        </div>
      )}
    </div>
  )
}
