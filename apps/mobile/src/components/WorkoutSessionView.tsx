import React, { useState, useEffect, useRef, useCallback } from "react";
import {
  View,
  Text,
  StyleSheet,
  ScrollView,
  TouchableOpacity,
  Alert,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { Ionicons } from "@expo/vector-icons";
import { useNavigation, useFocusEffect } from "@react-navigation/native";
import { NativeStackNavigationProp } from "@react-navigation/native-stack";

import {
  useWorkoutSession,
  isNoSetsRecordedError,
} from "../context/WorkoutSessionContext";
import { useDiscardSessionAndLeave } from "../hooks";
import { FeedbackModal } from "./FeedbackModal";
import { WorkoutHero } from "./WorkoutHero";
import { colors, spacing, borderRadius, typography } from "../theme";
import { RootStackParamList } from "../navigation/types";
import {
  ActiveSession,
  WORKOUT_GOALS,
  WorkoutGoal,
  MUSCLE_GROUPS,
  WorkoutFeedback,
} from "../types";
import { formatDuration } from "../utils";

interface WorkoutSessionViewProps {
  session: ActiveSession;
  // Se o Treino ainda existe; sem ele a tela sai ao finalizar/descartar
  workoutExists: boolean;
  goal?: WorkoutGoal;
  heroColors: [string, string];
  // Ações do hero (editar/excluir), renderizadas pela tela
  heroActions?: React.ReactNode;
  // Conteúdo abaixo da lista de exercícios, dentro do scroll
  footer?: React.ReactNode;
}

// Relógio do treino em andamento: MM:SS, ou H:MM:SS a partir de 1 hora
const formatClock = (seconds: number): string => {
  const hours = Math.floor(seconds / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  const secs = seconds % 60;
  const mm = mins.toString().padStart(2, "0");
  const ss = secs.toString().padStart(2, "0");
  return hours > 0 ? `${hours}:${mm}:${ss}` : `${mm}:${ss}`;
};

export const WorkoutSessionView: React.FC<WorkoutSessionViewProps> = ({
  session,
  workoutExists,
  goal,
  heroColors,
  heroActions,
  footer,
}) => {
  const navigation =
    useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const { finishSession } = useWorkoutSession();
  const { discardAndLeave, leaveIfWorkoutGone } =
    useDiscardSessionAndLeave(workoutExists);

  const [now, setNow] = useState(() => Date.now());
  const [feedbackVisible, setFeedbackVisible] = useState(false);
  const [finishing, setFinishing] = useState(false);

  // Marca a ida a um exercício, para abrir o fim automático só na volta
  const leftToExerciseRef = useRef(false);
  // Total de séries registradas quando o feedback foi cancelado
  const dismissedAtSetCountRef = useRef<number | null>(null);

  const recordedSets = session.exercises.reduce(
    (acc, e) => acc + e.sets.length,
    0
  );
  const totalSets = session.exercises.reduce(
    (acc, e) => acc + e.plannedSets,
    0
  );
  const totalExercises = session.exercises.length;
  const exercisesWithSets = session.exercises.filter(
    (e) => e.sets.length > 0
  ).length;

  // Nova sessão: esquece o cancelamento anterior
  useEffect(() => {
    dismissedAtSetCountRef.current = null;
  }, [session.id]);

  // Cronômetro por relógio de parede a partir de startedAt (sobrevive a reinícios)
  const startedAt = session.startedAt;
  useEffect(() => {
    setNow(Date.now());
    const interval = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(interval);
  }, [startedAt]);

  const elapsedSeconds = Math.max(
    0,
    Math.floor((now - new Date(startedAt).getTime()) / 1000)
  );

  const confirmDiscardSession = () => {
    Alert.alert(
      "Descartar treino",
      "Tem certeza que deseja descartar o treino em andamento? As séries registradas serão perdidas.",
      [
        { text: "Cancelar", style: "cancel" },
        {
          text: "Descartar",
          style: "destructive",
          onPress: discardAndLeave,
        },
      ]
    );
  };

  const openNoSetsAlert = () => {
    Alert.alert(
      "Nenhuma série registrada",
      "Você não registrou nenhuma série neste treino, então nada será salvo. Deseja descartar o treino?",
      [
        { text: "Voltar", style: "cancel" },
        {
          text: "Descartar treino",
          style: "destructive",
          onPress: discardAndLeave,
        },
      ]
    );
  };

  // Fluxo de finalização: sem séries explica e oferece descartar; com séries
  // pede o feedback
  const startFinishFlow = () => {
    if (recordedSets === 0) {
      openNoSetsAlert();
      return;
    }
    setFeedbackVisible(true);
  };

  const handleCancelFeedback = () => {
    dismissedAtSetCountRef.current = recordedSets;
    setFeedbackVisible(false);
  };

  const handleConfirmFeedback = async (feedback: WorkoutFeedback) => {
    if (finishing) return;

    setFinishing(true);
    try {
      const record = await finishSession(feedback);
      setFeedbackVisible(false);
      Alert.alert(
        "Treino Concluído!",
        `Parabéns! Você completou o treino em ${formatDuration(record.durationSeconds)}.`,
        [{ text: "Finalizar", onPress: leaveIfWorkoutGone }],
        { cancelable: false }
      );
    } catch (err) {
      if (isNoSetsRecordedError(err)) {
        setFeedbackVisible(false);
        openNoSetsAlert();
      } else {
        // A sessão foi mantida; o modal continua aberto para tentar de novo
        Alert.alert(
          "Não foi possível finalizar",
          `${
            err instanceof Error && err.message
              ? err.message
              : "Erro ao enviar o treino."
          }\n\nSeu treino em andamento foi mantido. Tente finalizar novamente.`
        );
      }
    } finally {
      setFinishing(false);
    }
  };

  // Ao voltar de um exercício com todos já executados, abre o fim do treino,
  // exceto se foi cancelado e nenhuma série nova foi registrada desde então
  useFocusEffect(
    useCallback(() => {
      if (!leftToExerciseRef.current) return;
      leftToExerciseRef.current = false;
      const dismissedAt = dismissedAtSetCountRef.current;
      const canAutoOpen = dismissedAt === null || recordedSets > dismissedAt;
      if (canAutoOpen && session.exercises.every((e) => e.sets.length > 0)) {
        startFinishFlow();
      }
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [session])
  );

  const handleExercisePress = (exerciseId: string) => {
    leftToExerciseRef.current = true;
    navigation.navigate("ExerciseSession", { exerciseId });
  };

  const getMuscleGroupInfo = (muscleGroup: string) =>
    MUSCLE_GROUPS.find((g) => g.key === muscleGroup);

  const goalInfo = goal ? WORKOUT_GOALS.find((g) => g.key === goal) : undefined;

  return (
    <SafeAreaView style={styles.container} edges={["top"]}>
      <ScrollView showsVerticalScrollIndicator={false}>
        <WorkoutHero
          gradientColors={heroColors}
          title={session.workoutName}
          onBack={() => navigation.goBack()}
          actions={heroActions}
          goalLabel={goalInfo?.label}
          badges={
            <View style={styles.activeTimerBadge}>
              <Ionicons name="time" size={18} color={colors.white} />
              <Text style={styles.activeTimerText}>
                {formatClock(elapsedSeconds)}
              </Text>
            </View>
          }
          stats={[
            {
              icon: "barbell-outline",
              value: `${exercisesWithSets}/${totalExercises}`,
              label: "Exercícios",
            },
            {
              icon: "layers-outline",
              value: `${recordedSets}/${totalSets}`,
              label: "Séries",
            },
          ]}
        />

        <View style={styles.section}>
          <Text style={styles.sectionTitle}>
            Toque em um exercício para registrar
          </Text>

          {session.exercises.map((exercise, index) => {
            const muscleGroup = getMuscleGroupInfo(exercise.muscleGroup);
            const done = exercise.sets.length;
            const isCompleted = done > 0 && done >= exercise.plannedSets;
            const extras = exercise.sets.filter((s) => s.isExtra).length;

            return (
              <TouchableOpacity
                key={exercise.exerciseId || `exercise-${index}`}
                style={[
                  styles.exerciseCard,
                  isCompleted && styles.exerciseCardCompleted,
                ]}
                onPress={() => handleExercisePress(exercise.exerciseId)}
                activeOpacity={0.7}
              >
                <View
                  style={[
                    styles.exerciseNumber,
                    { backgroundColor: muscleGroup?.color || colors.primary },
                    isCompleted && styles.exerciseNumberCompleted,
                  ]}
                >
                  {isCompleted ? (
                    <Ionicons name="checkmark" size={20} color={colors.white} />
                  ) : (
                    <Text style={styles.exerciseNumberText}>{index + 1}</Text>
                  )}
                </View>

                <View style={styles.exerciseInfo}>
                  <Text style={styles.exerciseName}>{exercise.name}</Text>
                  <Text style={styles.exerciseDetails}>
                    {muscleGroup?.label} • {exercise.plannedSets}×
                    {exercise.plannedReps}
                    {exercise.plannedWeight
                      ? ` • ${exercise.plannedWeight}kg`
                      : ""}
                  </Text>
                </View>

                <View
                  style={[
                    styles.progressBadge,
                    isCompleted && styles.progressBadgeCompleted,
                  ]}
                >
                  <Text
                    style={[
                      styles.progressBadgeText,
                      isCompleted && styles.progressBadgeTextCompleted,
                    ]}
                  >
                    {done}/{exercise.plannedSets}
                    {extras > 0 ? ` +${extras}` : ""}
                  </Text>
                </View>
                <Ionicons
                  name="chevron-forward"
                  size={20}
                  color={colors.textLight}
                />
              </TouchableOpacity>
            );
          })}
        </View>

        {footer}

        <View style={{ height: 100 }} />
      </ScrollView>

      <View style={styles.footer}>
        <View style={styles.activeFooter}>
          <TouchableOpacity
            style={styles.stopButton}
            onPress={confirmDiscardSession}
          >
            <Ionicons name="trash-outline" size={20} color={colors.error} />
            <Text style={styles.stopButtonText}>Descartar</Text>
          </TouchableOpacity>

          <TouchableOpacity
            style={styles.finishButton}
            onPress={startFinishFlow}
          >
            <Ionicons name="trophy" size={20} color={colors.white} />
            <Text style={styles.finishButtonText}>Finalizar treino</Text>
          </TouchableOpacity>
        </View>
      </View>

      <FeedbackModal
        visible={feedbackVisible}
        loading={finishing}
        onConfirm={handleConfirmFeedback}
        onCancel={handleCancelFeedback}
      />
    </SafeAreaView>
  );
};

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: colors.background,
  },
  activeTimerBadge: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.xs,
    backgroundColor: "rgba(0,0,0,0.3)",
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs,
    borderRadius: borderRadius.full,
  },
  activeTimerText: {
    fontSize: typography.md,
    fontWeight: typography.bold,
    color: colors.white,
  },
  section: {
    paddingHorizontal: spacing.lg,
    marginTop: spacing.lg,
  },
  sectionTitle: {
    fontSize: typography.lg,
    fontWeight: typography.bold,
    color: colors.textPrimary,
    marginBottom: spacing.md,
  },
  exerciseCard: {
    flexDirection: "row",
    alignItems: "center",
    backgroundColor: colors.surface,
    borderRadius: borderRadius.lg,
    padding: spacing.md,
    marginBottom: spacing.sm,
  },
  exerciseCardCompleted: {
    backgroundColor: `${colors.success}10`,
  },
  exerciseNumber: {
    width: 40,
    height: 40,
    borderRadius: borderRadius.full,
    alignItems: "center",
    justifyContent: "center",
  },
  exerciseNumberCompleted: {
    backgroundColor: colors.success,
  },
  exerciseNumberText: {
    fontSize: typography.md,
    fontWeight: typography.bold,
    color: colors.white,
  },
  exerciseInfo: {
    flex: 1,
    marginLeft: spacing.md,
  },
  exerciseName: {
    fontSize: typography.md,
    fontWeight: typography.semibold,
    color: colors.textPrimary,
  },
  exerciseDetails: {
    fontSize: typography.sm,
    color: colors.textSecondary,
    marginTop: spacing.xs,
  },
  progressBadge: {
    backgroundColor: colors.surfaceSecondary,
    paddingHorizontal: spacing.sm,
    paddingVertical: spacing.xs,
    borderRadius: borderRadius.full,
    marginRight: spacing.xs,
  },
  progressBadgeCompleted: {
    backgroundColor: colors.success,
  },
  progressBadgeText: {
    fontSize: typography.xs,
    fontWeight: typography.semibold,
    color: colors.textSecondary,
  },
  progressBadgeTextCompleted: {
    color: colors.white,
  },
  footer: {
    position: "absolute",
    bottom: 0,
    left: 0,
    right: 0,
    padding: spacing.lg,
    backgroundColor: colors.surface,
    borderTopWidth: 1,
    borderTopColor: colors.border,
  },
  activeFooter: {
    flexDirection: "row",
    gap: spacing.md,
  },
  stopButton: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "center",
    gap: spacing.sm,
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.lg,
    borderRadius: borderRadius.lg,
    borderWidth: 2,
    borderColor: colors.error,
  },
  stopButtonText: {
    fontSize: typography.md,
    fontWeight: typography.semibold,
    color: colors.error,
  },
  finishButton: {
    flex: 1,
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "center",
    gap: spacing.sm,
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.lg,
    borderRadius: borderRadius.lg,
    backgroundColor: colors.success,
  },
  finishButtonText: {
    fontSize: typography.md,
    fontWeight: typography.semibold,
    color: colors.white,
  },
});
